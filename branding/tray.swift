// Draws the menu bar icon: a black four-point spark (macOS tints it for light/dark mode).
import AppKit
for (name, px) in [("tray.png", 18), ("tray@2x.png", 36)] {
    let s = CGFloat(px)
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    let c = s / 2, r = s * 0.46, w = s * 0.13
    let p = NSBezierPath()
    p.move(to: NSPoint(x: c, y: c + r))
    p.curve(to: NSPoint(x: c + r, y: c), controlPoint1: NSPoint(x: c + w, y: c + w), controlPoint2: NSPoint(x: c + w, y: c + w))
    p.curve(to: NSPoint(x: c, y: c - r), controlPoint1: NSPoint(x: c + w, y: c - w), controlPoint2: NSPoint(x: c + w, y: c - w))
    p.curve(to: NSPoint(x: c - r, y: c), controlPoint1: NSPoint(x: c - w, y: c - w), controlPoint2: NSPoint(x: c - w, y: c - w))
    p.curve(to: NSPoint(x: c, y: c + r), controlPoint1: NSPoint(x: c - w, y: c + w), controlPoint2: NSPoint(x: c - w, y: c + w))
    NSColor.black.setFill(); p.fill()
    NSGraphicsContext.current = nil
    try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "branding/" + name))
}
