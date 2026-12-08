// Spark AI browser helper (Chrome/Edge/Brave "native messaging" host).
// The browser starts this when the Spark extension (and only it: see allowed_origins) connects.
// It forwards the extension's requests to the Spark AI app on this Mac, using the address and
// key Spark writes to ~/.ollama/spark-bridge.json, and streams the replies back.
import Foundation

let out = FileHandle.standardOutput
let writeLock = NSLock()

func send(_ obj: [String: Any]) {
    guard let data = try? JSONSerialization.data(withJSONObject: obj) else { return }
    var len = UInt32(data.count).littleEndian
    writeLock.lock()
    out.write(Data(bytes: &len, count: 4))
    out.write(data)
    writeLock.unlock()
}

func readMessage() -> [String: Any]? {
    let lenData = FileHandle.standardInput.readData(ofLength: 4)
    if lenData.count < 4 { return nil }
    let len = lenData.withUnsafeBytes { $0.load(as: UInt32.self) }
    let body = FileHandle.standardInput.readData(ofLength: Int(len))
    return (try? JSONSerialization.jsonObject(with: body)) as? [String: Any]
}

func bridge() -> (Int, String)? {
    let url = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".ollama/spark-bridge.json")
    guard let d = try? Data(contentsOf: url),
          let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any],
          let port = j["port"] as? Int, let token = j["token"] as? String else { return nil }
    return (port, token)
}

// only Spark's own API, nothing else on the machine
func allowed(_ path: String) -> Bool {
    path.hasPrefix("/api/v1/") && !path.contains("..")
}

func handle(_ msg: [String: Any]) async {
    let id = msg["id"] ?? 0
    if (msg["type"] as? String) == "ping" {
        send(["id": id, "done": true, "status": bridge() == nil ? 503 : 200])
        return
    }
    guard let path = msg["path"] as? String, allowed(path) else {
        send(["id": id, "done": true, "status": 400, "error": "not allowed"]); return
    }
    guard let (port, token) = bridge() else {
        send(["id": id, "done": true, "status": 503, "error": "Spark AI isn't open"]); return
    }
    var req = URLRequest(url: URL(string: "http://127.0.0.1:\(port)\(path)")!)
    req.httpMethod = (msg["method"] as? String) ?? "GET"
    req.setValue("token=\(token)", forHTTPHeaderField: "Cookie")
    req.timeoutInterval = 600
    if let body = msg["body"], !(body is NSNull), JSONSerialization.isValidJSONObject(body) {
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    }
    do {
        let (bytes, resp) = try await URLSession.shared.bytes(for: req)
        let status = (resp as? HTTPURLResponse)?.statusCode ?? 0
        for try await line in bytes.lines {
            send(["id": id, "line": line])
        }
        send(["id": id, "done": true, "status": status])
    } catch {
        send(["id": id, "done": true, "status": 502, "error": "Can't reach Spark AI. Is it open?"])
    }
}

@main
struct SparkBridge {
    static func main() async {
        await withTaskGroup(of: Void.self) { group in
            while let msg = readMessage() {
                group.addTask { await handle(msg) }
            }
        }
    }
}
