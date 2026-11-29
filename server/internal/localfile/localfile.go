// Package localfile 把上传的图片存在服务器的本地目录里。
//
// 还没开通云托管的对象存储时用：电脑当服务器给体验版用，照片和头像就存在这台电脑上。
// 数据库里存的是 local:// 开头的 ID（比如 local://records/0123…cdef.jpg），不存完整地址：
// 电脑换了 IP，地址会变，ID 不会。返回给小程序时，HTTP 层再把 ID 换成能直接显示的地址。
package localfile

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Prefix 是本地图片 ID 的前缀，和云存储 fileID 的 cloud:// 区分开。
const Prefix = "local://"

// MaxSize 是一张图片的大小上限。小程序上传前已经压缩过，正常的照片只有几百 KB。
const MaxSize = 10 << 20 // 10<<20 = 10×1024×1024 字节，也就是 10MB

// 两类图片各放一个子目录：records 是记录里的照片（病历、化验单），avatars 是猫的头像
var kinds = []string{"records", "avatars"}

// 允许的图片类型和对应的扩展名。类型按文件开头的字节判断（http.DetectContentType），
// 不信任文件名和请求头里写的类型：这两样客户端想写什么都行
var extByType = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// ID 的格式：local:// + 子目录 + / + 32 位十六进制的随机名 + 扩展名。
// 只认这种格式，所以由 ID 拼出来的路径只可能落在存放目录里面（不会出现 ../ 这类跳到别处的写法）
var idPattern = regexp.MustCompile(`^local://(` + strings.Join(kinds, "|") + `)/[0-9a-f]{32}\.(jpg|png|webp)$`)

// Save 可能返回的错误，service 层把它们换成给用户看的提示。
var (
	ErrBadKind  = errors.New("图片类别不正确")
	ErrNotImage = errors.New("不是支持的图片格式")
	ErrTooLarge = errors.New("图片太大")
)

// Store 是存放图片的本地目录。
type Store struct {
	dir string // 绝对路径
}

// New 打开存放图片的目录，目录不存在时自动建好。
func New(dir string) (*Store, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("图片目录 %s: %w", dir, err)
	}
	for _, k := range kinds {
		// 0o755：自己可读写，其他人只能读。0o 开头是八进制数字的写法
		if err := os.MkdirAll(filepath.Join(abs, k), 0o755); err != nil {
			return nil, fmt.Errorf("创建图片目录: %w", err)
		}
	}
	return &Store{dir: abs}, nil
}

// Dir 返回存放目录的绝对路径，启动日志里打印出来，方便知道照片存在哪、该备份哪里。
func (s *Store) Dir() string { return s.dir }

// ValidID 判断是不是格式正确的本地图片 ID。
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Save 保存一张图片，返回它的 ID。kind 是 records 或 avatars。
func (s *Store) Save(kind string, r io.Reader) (string, error) {
	if !slices.Contains(kinds, kind) {
		return "", ErrBadKind
	}
	// 先读开头判断类型，http.DetectContentType 最多看前 512 字节。
	// 图片比 512 字节小时 ReadFull 会返回 ErrUnexpectedEOF（读到的比要的少），这不算出错
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取图片: %w", err)
	}
	head = head[:n]
	ext, ok := extByType[http.DetectContentType(head)]
	if !ok {
		return "", ErrNotImage
	}
	name, err := randomName()
	if err != nil {
		return "", err
	}

	// 先写进同一个目录里的临时文件，写完再改名：中途出错不会留下半张图片；
	// 同一个目录里改名是一步完成的，读图片的请求不会读到写了一半的文件
	dir := filepath.Join(s.dir, kind)
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return "", fmt.Errorf("创建临时文件: %w", err)
	}
	// 改名成功后临时文件已经不在了，这次 Remove 只会返回一个被忽略的错误；没走到改名时，它负责清理
	defer os.Remove(tmp.Name())

	// 把读掉的开头拼回去（MultiReader 把几个 Reader 首尾相接），再接着读剩下的。
	// 最多读 MaxSize+1 字节：真读到了第 MaxSize+1 个字节，就说明图片超过了上限
	written, err := io.Copy(tmp, io.LimitReader(io.MultiReader(bytes.NewReader(head), r), MaxSize+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("写入图片: %w", err)
	}
	if written > MaxSize {
		return "", ErrTooLarge
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name+ext)); err != nil {
		return "", fmt.Errorf("保存图片: %w", err)
	}
	return Prefix + kind + "/" + name + ext, nil
}

// Path 返回图片 ID 对应的文件路径。ID 格式不对、或者文件不存在时返回 false。
func (s *Store) Path(id string) (string, bool) {
	p, ok := s.path(id)
	if !ok {
		return "", false
	}
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

// DeleteFiles 删除一批本地图片（记录被删、照片被换掉之后调用）。不是本地图片的 ID 跳过；文件已经不在了也不算错。
// 签名和 service.FileDeleter 一样，ctx 用不到，留着是为了和删除云存储文件的写法一致。
func (s *Store) DeleteFiles(ctx context.Context, ids []string) error {
	var errs []error
	for _, id := range ids {
		p, ok := s.path(id)
		if !ok {
			continue
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...) // 一个错误都没有时返回 nil
}

// path 把 ID 换成文件路径，不检查文件在不在。
func (s *Store) path(id string) (string, bool) {
	if !ValidID(id) {
		return "", false
	}
	// ID 里用的是 /，filepath.FromSlash 换成当前系统的路径分隔符（Windows 上是 \）
	return filepath.Join(s.dir, filepath.FromSlash(strings.TrimPrefix(id, Prefix))), true
}

// randomName 生成 32 位十六进制的随机文件名。
// 图片地址不要求登录就能打开（小程序的 <image> 带不了请求头），所以文件名必须猜不到：
// 用 crypto/rand（密码学安全的随机数），16 字节的随机数有 2^128 种可能
func randomName() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成随机文件名: %w", err)
	}
	return hex.EncodeToString(b), nil
}
