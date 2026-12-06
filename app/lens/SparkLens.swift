// Spark Lens: press ⌘⌥⌃Space anywhere. Your screen shrinks into a frame and a chat panel
// slides in beside it. Ask "what should I press to…?" and a local vision model looks at the
// picture, answers in a few steps, and a glowing ring shows the button to press.
//
// Privacy: the screen picture only goes to models running on this Mac (Spark AI's engine on
// 127.0.0.1:11434). Cloud models are never used. Nothing is saved; the picture is forgotten
// when the frame closes.
//
// Built by build-custom.sh into Spark AI.app/Contents/Resources/Spark Lens.app, and started
// by Spark AI. Needs Screen Recording permission (macOS asks the first time).

import AppKit
import Carbon.HIToolbox
import ScreenCaptureKit
import SwiftUI
import Vision

let engine = URL(string: "http://127.0.0.1:11434")!

// MARK: - screen picture + the text on it

struct ScreenText { let text: String; let box: CGRect } // box: 0-1, top-left origin

final class Snapshot {
    let image: CGImage
    var texts: [ScreenText] = []
    init(_ image: CGImage) { self.image = image }

    // Take the picture with ScreenCaptureKit (Lens's own permission), hiding Lens itself.
    // Falls back to the screencapture command if that fails.
    static func take() -> Snapshot? {
        if let img = captureWithSCK() { return Snapshot(img) }
        return takeWithCommand()
    }

    static func captureWithSCK() -> CGImage? {
        let done = DispatchSemaphore(value: 0)
        var result: CGImage?
        let scale = NSScreen.main?.backingScaleFactor ?? 2
        SCShareableContent.getExcludingDesktopWindows(false, onScreenWindowsOnly: true) { content, _ in
            guard let content,
                  let display = content.displays.first(where: { $0.displayID == CGMainDisplayID() }) ?? content.displays.first else {
                done.signal(); return
            }
            let me = content.applications.filter { $0.processID == getpid() }
            let filter = SCContentFilter(display: display, excludingApplications: me, exceptingWindows: [])
            let cfg = SCStreamConfiguration()
            cfg.width = Int(CGFloat(display.width) * scale)
            cfg.height = Int(CGFloat(display.height) * scale)
            cfg.showsCursor = false
            SCScreenshotManager.captureImage(contentFilter: filter, configuration: cfg) { img, _ in
                result = img
                done.signal()
            }
        }
        _ = done.wait(timeout: .now() + 5)
        return result
    }

    static func takeWithCommand() -> Snapshot? {
        let path = NSTemporaryDirectory() + "spark-lens-\(UUID().uuidString).png"
        defer { try? FileManager.default.removeItem(atPath: path) }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
        p.arguments = ["-x", "-m", "-t", "png", path] // silent, main display
        do { try p.run() } catch { return nil }
        p.waitUntilExit()
        guard let src = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
              let img = CGImageSourceCreateImageAtIndex(src, 0, nil) else { return nil }
        return Snapshot(img)
    }

    // true when macOS gave us an empty picture (no real Screen Recording permission)
    var isBlank: Bool {
        let w = 32, h = 20
        guard let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
                                  space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return false }
        ctx.draw(image, in: CGRect(x: 0, y: 0, width: w, height: h))
        guard let px = ctx.data?.assumingMemoryBound(to: UInt8.self) else { return false }
        var lo = 255, hi = 0
        for i in stride(from: 0, to: w * h * 4, by: 4) {
            let v = (Int(px[i]) + Int(px[i + 1]) + Int(px[i + 2])) / 3
            lo = min(lo, v); hi = max(hi, v)
        }
        return hi - lo < 6 // one flat colour everywhere: not a real screen
    }

    // read the words on screen (and where they are), so the answer's button can be ringed
    func readText() {
        let req = VNRecognizeTextRequest()
        req.recognitionLevel = .accurate
        req.usesLanguageCorrection = false
        try? VNImageRequestHandler(cgImage: image).perform([req])
        texts = (req.results ?? []).compactMap { o in
            guard let t = o.topCandidates(1).first?.string else { return nil }
            let b = o.boundingBox // bottom-left origin
            return ScreenText(text: t, box: CGRect(x: b.minX, y: 1 - b.maxY, width: b.width, height: b.height))
        }
    }

    // a smaller JPEG for the model
    func jpegBase64(maxWidth: CGFloat = 1024) -> String? {
        let w = CGFloat(image.width), h = CGFloat(image.height)
        let s = min(1, maxWidth / w)
        let size = NSSize(width: w * s, height: h * s)
        let out = NSImage(size: size)
        out.lockFocus()
        NSGraphicsContext.current?.imageInterpolation = .high
        NSImage(cgImage: image, size: NSSize(width: w, height: h)).draw(in: NSRect(origin: .zero, size: size))
        out.unlockFocus()
        guard let tiff = out.tiffRepresentation, let rep = NSBitmapImageRep(data: tiff),
              let jpg = rep.representation(using: .jpeg, properties: [.compressionFactor: 0.8]) else { return nil }
        return jpg.base64EncodedString()
    }

    // the on-screen text that best matches what the model said to click
    func find(_ label: String) -> CGRect? {
        let want = label.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: " \"'“”‘’.:"))
        guard !want.isEmpty else { return nil }
        var best: (score: Int, box: CGRect)?
        for t in texts {
            let have = t.text.lowercased().trimmingCharacters(in: .whitespaces)
            var score = 0
            if have == want { score = 100 }
            else if have.contains(want) { score = 60 - min(40, have.count - want.count) }
            else if want.contains(have) && have.count >= 3 { score = 30 }
            if score > 0, score > (best?.score ?? 0) { best = (score, t.box) }
        }
        return best?.box
    }
}

// MARK: - talking to the local model

struct Line: Identifiable { let id = UUID(); let me: Bool; var text: String }

@MainActor
final class Lens: ObservableObject {
    @Published var snap: Snapshot?
    @Published var shrunk = false
    @Published var lines: [Line] = []
    @Published var ring: CGRect?
    @Published var busy = false
    @Published var model = ""
    @Published var models: [String] = []
    @Published var problem: String?
    @Published var question = ""
    var thinking: Set<String> = []
    var task: Task<Void, Never>?

    func loadModels() async {
        problem = nil
        guard let (data, _) = try? await URLSession.shared.data(from: engine.appendingPathComponent("api/tags")),
              let j = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let ms = j["models"] as? [[String: Any]] else {
            problem = "Spark AI isn't running. Opening it now. Try again in a few seconds."
            NSWorkspace.shared.open(URL(fileURLWithPath: "/Applications/Spark AI.app"))
            return
        }
        var vision: [String] = []
        for m in ms {
            guard let name = m["name"] as? String, !name.contains("cloud") else { continue } // local only
            var req = URLRequest(url: engine.appendingPathComponent("api/show"))
            req.httpMethod = "POST"
            req.httpBody = try? JSONSerialization.data(withJSONObject: ["model": name])
            if let (d, _) = try? await URLSession.shared.data(for: req),
               let s = try? JSONSerialization.jsonObject(with: d) as? [String: Any],
               let caps = s["capabilities"] as? [String], caps.contains("vision") {
                vision.append(name)
                if caps.contains("thinking") { thinking.insert(name) }
            }
        }
        // the most accurate first
        let order = ["gemma4", "qwen3-vl:8b-instruct", "qwen3-vl", "qwen3.5", "gemma3", "llava"] // fastest first
        vision.sort { a, b in
            (order.firstIndex { a.hasPrefix($0) } ?? 99) < (order.firstIndex { b.hasPrefix($0) } ?? 99)
        }
        models = vision
        let saved = UserDefaults.standard.string(forKey: "lensModel") ?? ""
        if model.isEmpty || !vision.contains(model) { model = vision.contains(saved) ? saved : (vision.first ?? "") }
        warmUp()
        if vision.isEmpty { problem = "No model that can see pictures is installed. In Spark AI, download qwen3-vl or gemma3." }
    }

    // load the model into memory while the user is still typing, so the answer comes faster
    func warmUp() {
        guard !model.isEmpty else { return }
        UserDefaults.standard.set(model, forKey: "lensModel")
        var req = URLRequest(url: engine.appendingPathComponent("api/generate"))
        req.httpMethod = "POST"
        req.httpBody = try? JSONSerialization.data(withJSONObject: ["model": model, "keep_alive": "15m"])
        URLSession.shared.dataTask(with: req).resume()
    }

    func ask(_ q: String) {
        guard let snap, !q.trimmingCharacters(in: .whitespaces).isEmpty, !model.isEmpty else { return }
        lines.append(Line(me: true, text: q))
        lines.append(Line(me: false, text: ""))
        busy = true
        ring = nil
        let history = lines.dropLast(2)
        let words = snap.texts.prefix(90).map(\.text).joined(separator: " | ")
        let system = """
        You are Spark Lens: a fun, friendly buddy who can see the user's Mac screen right now. Talk like a cheerful friend, not a robot.
        Personality rules:
        - Share real opinions and enthusiasm ("I love the colours in this!"). Never say you don't have feelings or opinions, and never call yourself an AI model.
        - React to what the user just said. If they tell you something (like who a character is or why they set something up), \
        pick up on it, agree or add something fun you know about it, and use it from then on.
        - Don't re-describe the whole screen every time. Mention only the bits that matter to their message.
        - Keep it short: 2 to 4 sentences for chat. Notice small details to show you're really looking.
        For "how do I…" or "what should I press…" questions instead: give 1 to 4 short numbered steps using the exact words \
        on the buttons and menus, and if one thing on screen is the next thing to click, finish with a last line exactly like:
        CLICK: <the exact text of that button, link or menu>
        Only use a CLICK line for text that's really on screen. Never tell them to type passwords, and warn them before anything that deletes things or can't be undone.
        Text found on the screen (to help you read it): \(words)
        """
        var msgs: [[String: Any]] = [["role": "system", "content": system]]
        for l in history { msgs.append(["role": l.me ? "user" : "assistant", "content": l.text]) }
        var user: [String: Any] = ["role": "user", "content": q]
        if let b64 = snap.jpegBase64() { user["images"] = [b64] }
        msgs.append(user)
        var body: [String: Any] = ["model": model, "messages": msgs, "stream": true, "keep_alive": "15m", "options": ["num_predict": 400, "temperature": 0.8]]
        if thinking.contains(model) { body["think"] = false }

        task = Task {
            var req = URLRequest(url: engine.appendingPathComponent("api/chat"))
            req.httpMethod = "POST"
            req.timeoutInterval = 300
            req.httpBody = try? JSONSerialization.data(withJSONObject: body)
            do {
                let (bytes, _) = try await URLSession.shared.bytes(for: req)
                var text = ""
                for try await line in bytes.lines {
                    guard let d = line.data(using: .utf8),
                          let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any] else { continue }
                    if let e = j["error"] as? String { text += "\n(\(e))" }
                    if let m = j["message"] as? [String: Any], let c = m["content"] as? String { text += c }
                    self.show(text)
                }
                self.finish(text)
            } catch {
                if !Task.isCancelled { self.show("Couldn't reach the model. Is Spark AI open?") }
            }
            self.busy = false
        }
    }

    // show the answer without the CLICK line
    private func show(_ text: String) {
        let visible = text.components(separatedBy: "\n").filter { !$0.uppercased().hasPrefix("CLICK:") }.joined(separator: "\n")
        if !lines.isEmpty { lines[lines.count - 1].text = visible.trimmingCharacters(in: .whitespacesAndNewlines) }
    }

    private func finish(_ text: String) {
        show(text)
        guard let line = text.components(separatedBy: "\n").last(where: { $0.uppercased().hasPrefix("CLICK:") }) else { return }
        let label = String(line.dropFirst(6))
        withAnimation(.spring(duration: 0.5)) { ring = snap?.find(label) }
    }
}

// MARK: - the overlay

struct Ring: View {
    var body: some View {
        TimelineView(.animation) { t in
            let p = (sin(t.date.timeIntervalSinceReferenceDate * 4) + 1) / 2 // 0…1, pulsing
            RoundedRectangle(cornerRadius: 8)
                .stroke(LinearGradient(colors: [.purple, .pink, .orange], startPoint: .topLeading, endPoint: .bottomTrailing), lineWidth: 3)
                .shadow(color: .pink.opacity(0.9), radius: 6 + 8 * p)
                .scaleEffect(1 + 0.1 * p)
        }
    }
}

struct LensView: View {
    @ObservedObject var lens: Lens
    let close: () -> Void
    let retake: () -> Void

    var body: some View {
        GeometryReader { geo in
            let panel: CGFloat = 400
            let pad: CGFloat = 36
            let full = geo.size
            let aspect = lens.snap.map { CGFloat($0.image.width) / CGFloat($0.image.height) } ?? (full.width / full.height)
            let fw = min(full.width - panel - pad * 3, (full.height - pad * 2) * aspect)
            let frameSize = lens.shrunk ? CGSize(width: fw, height: fw / aspect) : full
            let frameOrigin = lens.shrunk ? CGPoint(x: pad, y: (full.height - fw / aspect) / 2) : .zero

            ZStack(alignment: .topLeading) {
                LinearGradient(colors: [Color(red: 0.07, green: 0.05, blue: 0.13), Color(red: 0.02, green: 0.02, blue: 0.04)], startPoint: .topLeading, endPoint: .bottomTrailing)
                    .opacity(lens.shrunk ? 1 : 0)

                if let snap = lens.snap {
                    ZStack(alignment: .topLeading) {
                        Image(decorative: snap.image, scale: 1).resizable().interpolation(.high)
                        if let r = lens.ring {
                            Ring()
                                .frame(width: r.width * frameSize.width + 16, height: r.height * frameSize.height + 12)
                                .offset(x: r.minX * frameSize.width - 8, y: r.minY * frameSize.height - 6)
                        }
                    }
                    .frame(width: frameSize.width, height: frameSize.height)
                    .clipShape(RoundedRectangle(cornerRadius: lens.shrunk ? 18 : 0))
                    .overlay(RoundedRectangle(cornerRadius: 18).stroke(.white.opacity(lens.shrunk ? 0.18 : 0), lineWidth: 1))
                    .shadow(color: .black.opacity(0.6), radius: lens.shrunk ? 30 : 0, y: 10)
                    .offset(x: frameOrigin.x, y: frameOrigin.y)
                }

                chat
                    .frame(width: panel, height: full.height - pad * 2)
                    .offset(x: full.width - panel - pad + (lens.shrunk ? 0 : panel + pad * 2), y: pad)
                    .opacity(lens.shrunk ? 1 : 0)
            }
        }
        .ignoresSafeArea()
    }

    var chat: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Image(systemName: "sparkles").foregroundStyle(LinearGradient(colors: [.purple, .pink], startPoint: .top, endPoint: .bottom))
                Text("Spark Lens").font(.system(size: 17, weight: .semibold))
                Spacer()
                Button(action: retake) { Image(systemName: "camera.viewfinder") }.buttonStyle(.plain).help("Take a new picture of the screen")
                Button(action: close) { Image(systemName: "xmark.circle.fill").font(.system(size: 18)) }.buttonStyle(.plain).help("Close (Esc)")
            }
            .foregroundStyle(.white)

            if !lens.models.isEmpty {
                Picker("", selection: $lens.model) { ForEach(lens.models, id: \.self) { Text($0) } }
                    .labelsHidden().controlSize(.small)
                    .onChange(of: lens.model) { _, _ in lens.warmUp() }
            }

            ScrollViewReader { sv in
                ScrollView {
                    VStack(alignment: .leading, spacing: 10) {
                        if lens.lines.isEmpty {
                            Text("Ask about anything on your screen, like \"what should I press to delete my account?\" or \"where do I change my wallpaper?\"")
                                .font(.system(size: 13)).foregroundStyle(.white.opacity(0.55))
                        }
                        if let p = lens.problem {
                            Label(p, systemImage: "exclamationmark.triangle").font(.system(size: 13)).foregroundStyle(.orange)
                        }
                        ForEach(lens.lines) { l in
                            Text(l.text.isEmpty ? "Looking at your screen…" : (try? AttributedString(markdown: l.text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(l.text))
                                .font(.system(size: 14))
                                .foregroundStyle(l.me ? .white : .white.opacity(l.text.isEmpty ? 0.5 : 0.92))
                                .padding(10)
                                .frame(maxWidth: .infinity, alignment: l.me ? .trailing : .leading)
                                .background(RoundedRectangle(cornerRadius: 12).fill(l.me ? Color.purple.opacity(0.35) : Color.white.opacity(0.07)))
                                .textSelection(.enabled)
                                .id(l.id)
                        }
                        if lens.ring != nil {
                            Label("The glowing ring shows what to press.", systemImage: "scope").font(.system(size: 12)).foregroundStyle(.pink.opacity(0.9))
                        }
                    }
                }
                .onChange(of: lens.lines.last?.text) { _, _ in if let id = lens.lines.last?.id { sv.scrollTo(id, anchor: .bottom) } }
            }

            HStack(spacing: 8) {
                TextField("What do you want to do?", text: $lens.question)
                    .textFieldStyle(.plain)
                    .font(.system(size: 14))
                    .onSubmit(send)
                    .padding(.horizontal, 12).padding(.vertical, 10)
                    .background(RoundedRectangle(cornerRadius: 12).fill(.white.opacity(0.08)))
                Button(action: send) {
                    Image(systemName: lens.busy ? "hourglass" : "arrow.up.circle.fill").font(.system(size: 26))
                        .foregroundStyle(LinearGradient(colors: [.purple, .pink], startPoint: .top, endPoint: .bottom))
                }
                .buttonStyle(.plain).disabled(lens.busy)
            }
            Text("Your screen picture stays on this Mac. Esc or ⌘⌥⌃Space to close.")
                .font(.system(size: 11)).foregroundStyle(.white.opacity(0.4))
        }
        .padding(18)
        .background(RoundedRectangle(cornerRadius: 20).fill(.ultraThinMaterial).environment(\.colorScheme, .dark))
        .overlay(RoundedRectangle(cornerRadius: 20).stroke(.white.opacity(0.12)))
    }

    func send() {
        let q = lens.question
        lens.question = ""
        lens.ask(q)
    }
}

final class KeyWindow: NSWindow {
    var onEsc: (() -> Void)?
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { true }
    override func cancelOperation(_ sender: Any?) { onEsc?() }
}

// MARK: - app + hotkey

@MainActor
final class App: NSObject, NSApplicationDelegate {
    let lens = Lens()
    var window: KeyWindow?
    var hotKey: EventHotKeyRef?
    var previous: NSRunningApplication?

    func applicationDidFinishLaunching(_ n: Notification) {
        // ⌘⌥⌃Space
        var spec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        InstallEventHandler(GetApplicationEventTarget(), { _, _, _ in
            Task { @MainActor in (NSApp.delegate as? App)?.toggle() }
            return noErr
        }, 1, &spec, nil, nil)
        let id = EventHotKeyID(signature: OSType(0x5350_4B4C), id: 1) // "SPKL"
        RegisterEventHotKey(UInt32(kVK_Space), UInt32(cmdKey | optionKey | controlKey), id, GetApplicationEventTarget(), 0, &hotKey)
        if CommandLine.arguments.contains("--open") { toggle() }
    }

    func toggle() { window == nil ? open() : close() }

    // can we see other apps' windows? (window names are only visible with Screen Recording)
    func canCapture() -> Bool {
        guard let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] else { return false }
        let me = ProcessInfo.processInfo.processIdentifier
        return list.contains { w in
            (w[kCGWindowOwnerPID as String] as? Int32) != me && !((w[kCGWindowName as String] as? String) ?? "").isEmpty
        }
    }

    func open() {
        // macOS can keep saying "no" here until Lens restarts, even after you allowed it,
        // so only ask when a picture really can't be taken
        if !CGPreflightScreenCaptureAccess() && !canCapture() {
            CGRequestScreenCaptureAccess() // macOS shows its permission prompt
            let a = NSAlert()
            a.messageText = "Spark Lens needs to see your screen"
            a.informativeText = "Turn on Spark Lens in System Settings → Privacy & Security → Screen & System Audio Recording, then press ⌘⌥⌃Space again. The picture only goes to AI models on this Mac."
            a.addButton(withTitle: "Open Settings")
            a.addButton(withTitle: "Not now")
            NSApp.activate(ignoringOtherApps: true)
            if a.runModal() == .alertFirstButtonReturn {
                NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")!)
            }
            return
        }
        previous = NSWorkspace.shared.frontmostApplication
        guard let snap = Snapshot.take(), let screen = NSScreen.main else { return }
        if snap.isBlank {
            let a = NSAlert()
            a.messageText = "Spark Lens got a blank picture"
            a.informativeText = "macOS isn't really letting Spark Lens see the screen yet (the switch may belong to an older copy).\n\nIn System Settings → Privacy & Security → Screen & System Audio Recording: select Spark Lens, click the – button to remove it, then press ⌘⌥⌃Space again and allow it when asked."
            a.addButton(withTitle: "Open Settings")
            a.addButton(withTitle: "Not now")
            NSApp.activate(ignoringOtherApps: true)
            if a.runModal() == .alertFirstButtonReturn {
                NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")!)
            }
            return
        }
        lens.snap = snap
        lens.lines = []
        lens.ring = nil
        lens.shrunk = false
        DispatchQueue.global(qos: .userInitiated).async { snap.readText() }
        Task { await lens.loadModels() }

        let w = KeyWindow(contentRect: screen.frame, styleMask: [.borderless], backing: .buffered, defer: false)
        w.level = .screenSaver
        w.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary]
        w.backgroundColor = .black
        w.isOpaque = true
        w.onEsc = { [weak self] in self?.close() }
        w.contentView = NSHostingView(rootView: LensView(lens: lens, close: { [weak self] in self?.close() }, retake: { [weak self] in self?.retake() }))
        w.setFrame(screen.frame, display: true)
        window = w
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { self.focusTyping(in: w.contentView) }
        // the screen picture starts full size, then shrinks into its frame
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) {
            withAnimation(.spring(duration: 0.55, bounce: 0.18)) { self.lens.shrunk = true }
        }
    }

    func close() {
        guard let w = window else { return }
        lens.task?.cancel()
        withAnimation(.easeIn(duration: 0.3)) { lens.shrunk = false }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
            w.orderOut(nil)
            self.window = nil
            self.lens.snap = nil // forget the picture
            self.lens.lines = []
            self.previous?.activate()
        }
    }

    // put the cursor in the question box
    func focusTyping(in v: NSView?) {
        guard let v else { return }
        if let tf = v as? NSTextField, tf.isEditable { window?.makeFirstResponder(tf); return }
        for sub in v.subviews { focusTyping(in: sub) }
    }

    // hide, take a fresh picture, show again (keeps the chat)
    func retake() {
        guard let w = window else { return }
        w.orderOut(nil)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
            if let snap = Snapshot.take() {
                self.lens.snap = snap
                self.lens.ring = nil
                DispatchQueue.global(qos: .userInitiated).async { snap.readText() }
            }
            w.makeKeyAndOrderFront(nil)
        }
    }
}

@main
struct Main {
    @MainActor static func main() {
        let app = NSApplication.shared
        let delegate = App()
        app.delegate = delegate
        app.setActivationPolicy(.accessory) // no Dock icon
        app.run()
    }
}
