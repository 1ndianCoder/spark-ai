// Draws the installer window background: dark gradient, a glowing arrow and "Drag to Applications".
// swiftc background.swift -o bg && ./bg background.png   (1320x800 = 660x400 @2x)
import AppKit

let W: CGFloat = 1920, H: CGFloat = 800 // 960x400 points: Finder won't make the window narrower
let img = NSImage(size: NSSize(width: W, height: H))
img.lockFocus()
let ctx = NSGraphicsContext.current!.cgContext
// background gradient: deep purple to black
let bg = NSGradient(colors: [NSColor(red: 0.10, green: 0.07, blue: 0.20, alpha: 1), NSColor(red: 0.02, green: 0.02, blue: 0.04, alpha: 1)])!
bg.draw(in: NSRect(x: 0, y: 0, width: W, height: H), angle: -60)
// everything below is laid out for a 660-wide window: centre it in the wider one
ctx.translateBy(x: 300, y: 0)
// soft glows behind where the two icons sit
for (x, c) in [(330.0, NSColor(red: 0.55, green: 0.45, blue: 1, alpha: 0.28)), (990.0, NSColor(red: 0.95, green: 0.45, blue: 0.75, alpha: 0.22))] {
    let g = NSGradient(colors: [c, c.withAlphaComponent(0)])!
    g.draw(fromCenter: NSPoint(x: x, y: 430), radius: 0, toCenter: NSPoint(x: x, y: 430), radius: 260, options: [])
}
// the arrow: a gradient shaft with a head, purple → pink
let arrow = NSBezierPath()
arrow.move(to: NSPoint(x: 520, y: 445)); arrow.line(to: NSPoint(x: 760, y: 445)); arrow.line(to: NSPoint(x: 760, y: 470))
arrow.line(to: NSPoint(x: 810, y: 430)); arrow.line(to: NSPoint(x: 760, y: 390)); arrow.line(to: NSPoint(x: 760, y: 415))
arrow.line(to: NSPoint(x: 520, y: 415)); arrow.close()
ctx.saveGState()
ctx.setShadow(offset: .zero, blur: 30, color: NSColor(red: 0.75, green: 0.5, blue: 1, alpha: 0.9).cgColor)
arrow.addClip()
NSGradient(colors: [NSColor(red: 0.55, green: 0.55, blue: 0.97, alpha: 1), NSColor(red: 0.96, green: 0.45, blue: 0.71, alpha: 1)])!
    .draw(in: NSRect(x: 520, y: 390, width: 290, height: 80), angle: 0)
ctx.restoreGState()
// soft light plates behind the icon names (Finder draws them in dark text)
for x in [330.0, 990.0] {
    let plate = NSBezierPath(roundedRect: NSRect(x: x - 140, y: 197, width: 280, height: 46), xRadius: 23, yRadius: 23)
    NSColor(white: 1, alpha: 0.82).setFill()
    plate.fill()
}
// text
func text(_ s: String, size: CGFloat, y: CGFloat, alpha: CGFloat, weight: NSFont.Weight) {
    let p = NSMutableParagraphStyle(); p.alignment = .center
    let a: [NSAttributedString.Key: Any] = [.font: NSFont.systemFont(ofSize: size, weight: weight), .foregroundColor: NSColor(white: 1, alpha: alpha), .paragraphStyle: p]
    NSString(string: s).draw(in: NSRect(x: -300, y: y, width: W, height: size * 1.4), withAttributes: a)
}
text("Spark AI", size: 54, y: 650, alpha: 0.95, weight: .bold)
text("Drag the app onto Applications to install", size: 26, y: 95, alpha: 0.6, weight: .medium)
img.unlockFocus()
let rep = NSBitmapImageRep(data: img.tiffRepresentation!)!
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
