package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/service"
)

// petRequest 是新建、修改猫咪时的请求体。修改时也提交完整表单。
type petRequest struct {
	Name         string      `json:"name"`
	AvatarFileID string      `json:"avatar_file_id"`
	Breed        string      `json:"breed"`
	Gender       string      `json:"gender"`
	Birthday     *datex.Date `json:"birthday"`
	Neutered     bool        `json:"neutered"`
	Note         string      `json:"note"`
}

func (r petRequest) input() service.PetInput {
	return service.PetInput{
		Name:         r.Name,
		AvatarFileID: r.AvatarFileID,
		Breed:        r.Breed,
		Gender:       r.Gender,
		Birthday:     r.Birthday,
		Neutered:     r.Neutered,
		Note:         r.Note,
	}
}

type petDTO struct {
	ID           uint64      `json:"id"`
	Name         string      `json:"name"`
	AvatarFileID string      `json:"avatar_file_id"`
	Breed        string      `json:"breed"`
	Gender       string      `json:"gender"`
	Birthday     *datex.Date `json:"birthday"`
	Neutered     bool        `json:"neutered"`
	Note         string      `json:"note"`
	Archived     bool        `json:"archived"`
	CreatedAt    time.Time   `json:"created_at"`
}

func toPetDTO(p *model.Pet) petDTO {
	return petDTO{
		ID:           p.ID,
		Name:         p.Name,
		AvatarFileID: p.AvatarFileID,
		Breed:        p.Breed,
		Gender:       p.Gender,
		Birthday:     p.Birthday,
		Neutered:     p.Neutered,
		Note:         p.Note,
		Archived:     p.Archived(),
		CreatedAt:    p.CreatedAt,
	}
}

// listPets 对应 GET /pets?archived=1。返回 {"items": [...]}，和其他列表接口格式一致。
func (h *api) listPets(c *gin.Context) error {
	pets, err := h.svc.Pets.List(c.Request.Context(), actorOf(c), c.Query("archived") == "1")
	if err != nil {
		return err
	}
	items := make([]petDTO, 0, len(pets))
	for i := range pets {
		items = append(items, toPetDTO(&pets[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
	return nil
}

// createPet 对应 POST /pets。
func (h *api) createPet(c *gin.Context) error {
	var req petRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	p, err := h.svc.Pets.Create(c.Request.Context(), actorOf(c), req.input())
	if err != nil {
		return err
	}
	c.JSON(http.StatusCreated, toPetDTO(p))
	return nil
}

// getPet 对应 GET /pets/:id。
func (h *api) getPet(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	p, err := h.svc.Pets.Get(c.Request.Context(), actorOf(c), id)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toPetDTO(p))
	return nil
}

// updatePet 对应 PUT /pets/:id。用 PUT 是因为提交的是完整表单（整体替换），不是只改某几个字段。
func (h *api) updatePet(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	var req petRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	p, err := h.svc.Pets.Update(c.Request.Context(), actorOf(c), id, req.input())
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toPetDTO(p))
	return nil
}

// archivePet 对应 POST /pets/:id/archive。
func (h *api) archivePet(c *gin.Context) error {
	return h.changeArchive(c, h.svc.Pets.Archive)
}

// unarchivePet 对应 POST /pets/:id/unarchive。
func (h *api) unarchivePet(c *gin.Context) error {
	return h.changeArchive(c, h.svc.Pets.Unarchive)
}

// changeArchive 是归档和取消归档的共同部分。fn 是「方法值」：h.svc.Pets.Archive 这种写法
// 把方法和它的接收者绑在一起，可以像普通函数一样传来传去。
func (h *api) changeArchive(c *gin.Context, fn func(context.Context, service.Actor, uint64) (*model.Pet, error)) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	p, err := fn(c.Request.Context(), actorOf(c), id)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toPetDTO(p))
	return nil
}
