// winhelper: the native helper behind Ollama Custom's file and window tools (macOS).
//
//   winhelper windows                          → every real window on every desktop
//   winhelper elements <pid> <window title>    → clickable things with exact frames
//   winhelper ocr <image file>                 → text in an image, with boxes
//   winhelper pdftext <pdf file> [max chars]   → the text of a PDF
//   winhelper activate <pid> <window title>    → bring that window to the front
//   winhelper click <x> <y> [left|right] [count]
//   winhelper drag <x1> <y1> <x2> <y2>
//   winhelper scroll <x> <y> <lines>
//   winhelper type <text>
//   winhelper key <keycode> [cmd,shift,option,ctrl]
//
// It only acts when Ollama asks it to; Ollama decides what's allowed. Build:
//   swiftc -O winhelper.swift -o winhelper

import AppKit
import ApplicationServices
import Foundation
import PDFKit
import Vision

func out(_ v: Any) {
    let data = try! JSONSerialization.data(withJSONObject: v, options: [])
    FileHandle.standardOutput.write(data)
}

func attr(_ e: AXUIElement, _ name: String) -> AnyObject? {
    var v: AnyObject?
    return AXUIElementCopyAttributeValue(e, name as CFString, &v) == .success ? v : nil
}

func str(_ e: AXUIElement, _ name: String) -> String {
    if let s = attr(e, name) as? String { return s }
    return ""
}

func frame(_ e: AXUIElement) -> CGRect? {
    guard let p = attr(e, kAXPositionAttribute), let s = attr(e, kAXSizeAttribute) else { return nil }
    var pt = CGPoint.zero, sz = CGSize.zero
    AXValueGetValue(p as! AXValue, .cgPoint, &pt)
    AXValueGetValue(s as! AXValue, .cgSize, &sz)
    return CGRect(origin: pt, size: sz)
}

let wanted: Set<String> = [
    "AXButton", "AXRow", "AXCell", "AXLink", "AXMenuItem", "AXMenuButton", "AXStaticText", "AXTab",
    "AXRadioButton", "AXCheckBox", "AXPopUpButton", "AXTextField", "AXTextArea", "AXComboBox",
    "AXDisclosureTriangle", "AXSearchField", "AXImage", "AXHeading", "AXTreeItem",
]

func elements(pid: pid_t, title: String) {
    let app = AXUIElementCreateApplication(pid)
    AXUIElementSetMessagingTimeout(app, 1.5)
    let wins = (attr(app, kAXWindowsAttribute) as? [AXUIElement]) ?? []
    guard let win = wins.first(where: { str($0, kAXTitleAttribute) == title }) ?? wins.first else {
        out(["error": "no window"]); return
    }
    let bounds = frame(win) ?? .zero
    var found: [[Any]] = []
    var stack: [(AXUIElement, Int)] = [(win, 0)]
    let start = Date()
    var visited = 0
    while let (e, depth) = stack.popLast(), found.count < 500, visited < 20000, Date().timeIntervalSince(start) < 4 {
        visited += 1
        let role = str(e, kAXRoleAttribute)
        if wanted.contains(role), let f = frame(e), f.width >= 4, f.height >= 4,
           bounds.intersects(f) {
            var name = str(e, kAXTitleAttribute)
            if name.isEmpty { name = str(e, kAXDescriptionAttribute) }
            if name.isEmpty, let v = attr(e, kAXValueAttribute) as? String { name = v }
            if name.isEmpty { name = str(e, kAXHelpAttribute) }
            name = name.split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
            if !name.isEmpty {
                found.append([String(role.dropFirst(2)), String(name.prefix(220)), Int(f.minX), Int(f.minY), Int(f.width), Int(f.height)])
            }
        }
        if depth < 40, let kids = attr(e, kAXChildrenAttribute) as? [AXUIElement] {
            for k in kids.reversed() { stack.append((k, depth + 1)) }
        }
    }
    // an open right-click or pop-up menu belongs to the app, not the window: add its items
    for child in (attr(app, kAXChildrenAttribute) as? [AXUIElement]) ?? [] where str(child, kAXRoleAttribute) == "AXMenu" {
        for item in (attr(child, kAXChildrenAttribute) as? [AXUIElement]) ?? [] {
            if str(item, kAXRoleAttribute) != "AXMenuItem" { continue }
            var title = str(item, kAXTitleAttribute)
            if title.isEmpty { title = str(item, kAXDescriptionAttribute) }
            if title.isEmpty, let v = attr(item, kAXValueAttribute) as? String { title = v }
            if title.isEmpty {
                // some apps put the label on a text child instead
                for c in (attr(item, kAXChildrenAttribute) as? [AXUIElement]) ?? [] {
                    let t = str(c, kAXTitleAttribute) + str(c, kAXDescriptionAttribute) + ((attr(c, kAXValueAttribute) as? String) ?? "")
                    if !t.isEmpty { title = t; break }
                }
            }
            if title.isEmpty { title = "(unlabelled)" }
            if let f = frame(item), f.width >= 4 {
                found.append(["MenuItem", String(title.prefix(60)), Int(f.minX), Int(f.minY), Int(f.width), Int(f.height)])
            }
        }
    }
    out(["window": [Int(bounds.minX), Int(bounds.minY), Int(bounds.width), Int(bounds.height)], "items": found])
}

// Live Text style recognition; boxes are fractions of the image (0-1, top-left origin)
func ocr(path: String) {
    guard let img = NSImage(contentsOfFile: path), let cg = img.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
        out(["error": "can't read image"]); return
    }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    req.usesLanguageCorrection = false
    try? VNImageRequestHandler(cgImage: cg, options: [:]).perform([req])
    var found: [[Any]] = []
    for r in req.results ?? [] {
        guard let t = r.topCandidates(1).first else { continue }
        let b = r.boundingBox
        found.append([t.string, b.minX, 1 - b.maxY, b.width, b.height])
    }
    out(["items": found])
}

// scroll the wheel at a screen point (lines; negative = down)
func scroll(x: Double, y: Double, lines: Int32) {
    let p = CGPoint(x: x, y: y)
    CGEvent(mouseEventSource: nil, mouseType: .mouseMoved, mouseCursorPosition: p, mouseButton: .left)?.post(tap: .cghidEventTap)
    usleep(50_000)
    let step: Int32 = lines < 0 ? -1 : 1
    for _ in 0..<min(abs(lines), 200) {
        CGEvent(scrollWheelEvent2Source: nil, units: .line, wheelCount: 1, wheel1: step, wheel2: 0, wheel3: 0)?.post(tap: .cghidEventTap)
        usleep(12_000)
    }
    out(["ok": true])
}

func windows() {
    let list = (CGWindowListCopyWindowInfo([.excludeDesktopElements], kCGNullWindowID) as? [[String: Any]]) ?? []
    var found: [[String: Any]] = []
    for w in list {
        guard (w[kCGWindowLayer as String] as? Int) == 0,
              let b = w[kCGWindowBounds as String] as? [String: Any],
              let width = b["Width"] as? Double, let height = b["Height"] as? Double,
              width > 160, height > 120 else { continue }
        let name = (w[kCGWindowName as String] as? String) ?? ""
        let on = (w[kCGWindowIsOnscreen as String] as? Bool) ?? false
        if name.isEmpty && !on { continue }
        found.append([
            "id": w[kCGWindowNumber as String] as? Int ?? 0,
            "app": w[kCGWindowOwnerName as String] as? String ?? "",
            "pid": w[kCGWindowOwnerPID as String] as? Int ?? 0,
            "name": name, "on": on,
            "x": b["X"] as? Double ?? 0, "y": b["Y"] as? Double ?? 0, "w": width, "h": height,
        ])
    }
    out(["windows": found])
}

func activate(pid: pid_t, title: String) {
    let app = AXUIElementCreateApplication(pid)
    AXUIElementSetMessagingTimeout(app, 1.5)
    if let wins = attr(app, kAXWindowsAttribute) as? [AXUIElement],
       let w = wins.first(where: { str($0, kAXTitleAttribute) == title }) {
        AXUIElementPerformAction(w, kAXRaiseAction as CFString)
    }
    NSRunningApplication(processIdentifier: pid)?.activate(options: [.activateIgnoringOtherApps])
    usleep(350_000)
    out(["ok": true])
}

func post(_ e: CGEvent?) { e?.post(tap: .cghidEventTap) }

func click(x: Double, y: Double, right: Bool, count: Int) {
    let p = CGPoint(x: x, y: y)
    let (down, up, btn): (CGEventType, CGEventType, CGMouseButton) = right ? (.rightMouseDown, .rightMouseUp, .right) : (.leftMouseDown, .leftMouseUp, .left)
    post(CGEvent(mouseEventSource: nil, mouseType: .mouseMoved, mouseCursorPosition: p, mouseButton: .left))
    usleep(40_000)
    for i in 1...max(1, min(count, 3)) {
        let d = CGEvent(mouseEventSource: nil, mouseType: down, mouseCursorPosition: p, mouseButton: btn)
        d?.setIntegerValueField(.mouseEventClickState, value: Int64(i)); post(d)
        let u = CGEvent(mouseEventSource: nil, mouseType: up, mouseCursorPosition: p, mouseButton: btn)
        u?.setIntegerValueField(.mouseEventClickState, value: Int64(i)); post(u)
        usleep(50_000)
    }
    out(["ok": true])
}

func drag(_ x1: Double, _ y1: Double, _ x2: Double, _ y2: Double) {
    let a = CGPoint(x: x1, y: y1), b = CGPoint(x: x2, y: y2)
    post(CGEvent(mouseEventSource: nil, mouseType: .mouseMoved, mouseCursorPosition: a, mouseButton: .left))
    usleep(50_000)
    post(CGEvent(mouseEventSource: nil, mouseType: .leftMouseDown, mouseCursorPosition: a, mouseButton: .left))
    usleep(250_000)
    for i in 1...18 {
        let t = Double(i) / 18
        post(CGEvent(mouseEventSource: nil, mouseType: .leftMouseDragged, mouseCursorPosition: CGPoint(x: x1 + (x2 - x1) * t, y: y1 + (y2 - y1) * t), mouseButton: .left))
        usleep(20_000)
    }
    usleep(350_000)
    post(CGEvent(mouseEventSource: nil, mouseType: .leftMouseDragged, mouseCursorPosition: b, mouseButton: .left))
    usleep(150_000)
    post(CGEvent(mouseEventSource: nil, mouseType: .leftMouseUp, mouseCursorPosition: b, mouseButton: .left))
    out(["ok": true])
}

func typeText(_ text: String) {
    for ch in text.utf16 {
        var c = ch
        for down in [true, false] {
            let e = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: down)
            e?.keyboardSetUnicodeString(stringLength: 1, unicodeString: &c)
            post(e)
        }
        usleep(8_000)
    }
    out(["ok": true])
}

func key(code: UInt16, mods: String) {
    var flags: CGEventFlags = []
    for m in mods.split(separator: ",") {
        switch m {
        case "cmd": flags.insert(.maskCommand)
        case "shift": flags.insert(.maskShift)
        case "option": flags.insert(.maskAlternate)
        case "ctrl": flags.insert(.maskControl)
        default: break
        }
    }
    for down in [true, false] {
        let e = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: down)
        if !flags.isEmpty { e?.flags = flags }
        post(e)
    }
    out(["ok": true])
}

func pdfText(path: String, max: Int) {
    guard let doc = PDFDocument(url: URL(fileURLWithPath: path)) else { out(["error": "can't open that PDF"]); return }
    var text = ""
    for i in 0..<doc.pageCount {
        if let t = doc.page(at: i)?.string { text += t + "\n\n" }
        if text.count > max { break }
    }
    out(["text": String(text.prefix(max)), "pages": doc.pageCount])
}

// Spark AI: turn an HTML file into a nicely paged A4 PDF (for "make me a PDF of…")
func htmlToPDF(_ src: String, _ dst: String) {
    guard let data = FileManager.default.contents(atPath: src),
          let text = NSAttributedString(html: data, options: [.characterEncoding: String.Encoding.utf8.rawValue], documentAttributes: nil) else {
        FileHandle.standardError.write("can't read html\n".data(using: .utf8)!); exit(1)
    }
    let page = NSSize(width: 595, height: 842) // A4 in points
    let margin: CGFloat = 54
    let info = NSPrintInfo()
    info.paperSize = page
    info.topMargin = margin; info.bottomMargin = margin; info.leftMargin = margin; info.rightMargin = margin
    info.horizontalPagination = .fit
    info.verticalPagination = .automatic
    info.jobDisposition = .save
    info.dictionary()[NSPrintInfo.AttributeKey.jobSavingURL] = URL(fileURLWithPath: dst)
    let view = NSTextView(frame: NSRect(x: 0, y: 0, width: page.width - margin * 2, height: 10))
    view.textStorage?.setAttributedString(text)
    view.isVerticallyResizable = true
    view.sizeToFit()
    let op = NSPrintOperation(view: view, printInfo: info)
    op.showsPrintPanel = false
    op.showsProgressPanel = false
    exit(op.run() ? 0 : 1)
}

let args = CommandLine.arguments
let n = args.count
if n >= 2 && args[1] == "windows" { windows(); exit(0) }
if n >= 4 && args[1] == "topdf" { _ = NSApplication.shared; htmlToPDF(args[2], args[3]) }
if n >= 4 && args[1] == "activate", let pid = Int32(args[2]) { activate(pid: pid, title: args[3]); exit(0) }
if n >= 4 && args[1] == "click", let x = Double(args[2]), let y = Double(args[3]) {
    click(x: x, y: y, right: n > 4 && args[4] == "right", count: n > 5 ? Int(args[5]) ?? 1 : 1); exit(0)
}
if n >= 6 && args[1] == "drag", let a = Double(args[2]), let b = Double(args[3]), let c = Double(args[4]), let d = Double(args[5]) { drag(a, b, c, d); exit(0) }
if n >= 3 && args[1] == "type" { typeText(args[2]); exit(0) }
if n >= 3 && args[1] == "key", let code = UInt16(args[2]) { key(code: code, mods: n > 3 ? args[3] : ""); exit(0) }
if n >= 3 && args[1] == "pdftext" { pdfText(path: args[2], max: n > 3 ? Int(args[3]) ?? 60000 : 60000); exit(0) }
if args.count >= 5 && args[1] == "scroll", let x = Double(args[2]), let y = Double(args[3]), let n = Int32(args[4]) {
    scroll(x: x, y: y, lines: n)
    exit(0)
}
if args.count >= 3 && args[1] == "elements", let pid = Int32(args[2]) {
    elements(pid: pid, title: args.count > 3 ? args[3] : "")
} else if args.count >= 3 && args[1] == "ocr" {
    ocr(path: args[2])
} else {
    FileHandle.standardError.write("usage: winhelper elements <pid> <title> | ocr <image>\n".data(using: .utf8)!)
    exit(2)
}
