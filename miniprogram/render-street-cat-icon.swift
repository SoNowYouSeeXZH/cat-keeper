// 本项目自绘的街猫导航图标。只导出这两张 PNG，不修改其他 tab 图标。
// 在 macOS 的 miniprogram 目录运行：swift render-street-cat-icon.swift
import AppKit

let outputDirectory = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent()
    .appendingPathComponent("src/assets/tabbar")
let size = 81
let outlineColor = NSColor(srgbRed: 138 / 255, green: 128 / 255, blue: 121 / 255, alpha: 1)
let activeColor = NSColor(srgbRed: 240 / 255, green: 124 / 255, blue: 60 / 255, alpha: 1)

func catHead() -> NSBezierPath {
    let path = NSBezierPath()
    // 两只耳朵加圆润脸颊，与首页的房子轮廓明显区分。
    path.move(to: NSPoint(x: 16, y: 47))
    path.line(to: NSPoint(x: 14, y: 68))
    path.curve(to: NSPoint(x: 17, y: 70), controlPoint1: NSPoint(x: 14, y: 70), controlPoint2: NSPoint(x: 15, y: 71))
    path.line(to: NSPoint(x: 30, y: 61))
    path.curve(to: NSPoint(x: 51, y: 61), controlPoint1: NSPoint(x: 36, y: 64), controlPoint2: NSPoint(x: 45, y: 64))
    path.line(to: NSPoint(x: 64, y: 70))
    path.curve(to: NSPoint(x: 67, y: 68), controlPoint1: NSPoint(x: 66, y: 71), controlPoint2: NSPoint(x: 67, y: 70))
    path.line(to: NSPoint(x: 65, y: 47))
    path.curve(to: NSPoint(x: 69, y: 35), controlPoint1: NSPoint(x: 68, y: 44), controlPoint2: NSPoint(x: 69, y: 40))
    path.curve(to: NSPoint(x: 40.5, y: 12), controlPoint1: NSPoint(x: 69, y: 20), controlPoint2: NSPoint(x: 56, y: 12))
    path.curve(to: NSPoint(x: 12, y: 35), controlPoint1: NSPoint(x: 25, y: 12), controlPoint2: NSPoint(x: 12, y: 20))
    path.curve(to: NSPoint(x: 16, y: 47), controlPoint1: NSPoint(x: 12, y: 40), controlPoint2: NSPoint(x: 13, y: 44))
    path.close()
    path.lineWidth = 4.5
    path.lineJoinStyle = .round
    return path
}

func render(active: Bool) throws {
    guard let bitmap = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size,
        bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true,
        isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: size * 4, bitsPerPixel: 32
    ), let context = NSGraphicsContext(bitmapImageRep: bitmap) else {
        fatalError("无法创建透明图标画布")
    }
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = context
    context.cgContext.clear(CGRect(x: 0, y: 0, width: size, height: size))
    context.shouldAntialias = true
    (active ? activeColor : outlineColor).set()
    let head = catHead()
    if active { head.fill() } else { head.stroke() }

    // 选中态的五官镂空，底部导航换背景时仍能正常显示；未选中态用同色线条。
    if active { context.cgContext.setBlendMode(.clear) }
    for x in [30.0, 51.0] {
        NSBezierPath(ovalIn: NSRect(x: x - 2.4, y: 39, width: 4.8, height: 4.8)).fill()
    }
    let mouth = NSBezierPath()
    mouth.move(to: NSPoint(x: 37.5, y: 34))
    mouth.line(to: NSPoint(x: 40.5, y: 31))
    mouth.line(to: NSPoint(x: 43.5, y: 34))
    mouth.move(to: NSPoint(x: 40.5, y: 31))
    mouth.line(to: NSPoint(x: 40.5, y: 27))
    mouth.curve(to: NSPoint(x: 34, y: 25), controlPoint1: NSPoint(x: 38, y: 24), controlPoint2: NSPoint(x: 36, y: 23))
    mouth.move(to: NSPoint(x: 40.5, y: 27))
    mouth.curve(to: NSPoint(x: 47, y: 25), controlPoint1: NSPoint(x: 43, y: 24), controlPoint2: NSPoint(x: 45, y: 23))
    mouth.lineWidth = 3
    mouth.lineCapStyle = .round
    mouth.lineJoinStyle = .round
    mouth.stroke()
    NSGraphicsContext.restoreGraphicsState()

    guard let png = bitmap.representation(using: .png, properties: [:]) else {
        fatalError("无法导出 PNG")
    }
    let name = active ? "street-cats-active.png" : "street-cats.png"
    try png.write(to: outputDirectory.appendingPathComponent(name), options: .atomic)
    print("已导出 \(name)：\(size)×\(size)，透明背景")
}

try render(active: false)
try render(active: true)
