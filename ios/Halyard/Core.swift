import Foundation
import Halyardcore

/// The running Halyard core, the same Go engine the desktop app runs, started inside this process, and a small client for its loopback JSON API.
final class CoreClient {
    static let shared = CoreClient()
    private var core: HalyardMobileCore?

    func start() throws {
        if core != nil { return }
        let dir = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true).appendingPathComponent("halyard")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var err: NSError?
        core = HalyardMobileStart(dir.path, &err)
        if let err = err { throw err }
    }

    private func request(_ path: String, method: String = "GET", query: [String: String] = [:], body: Data? = nil, contentType: String = "application/json", timeout: TimeInterval = 60) -> URLRequest {
        var c = URLComponents(string: core!.url() + path)!
        let items = query.filter { !$0.value.isEmpty }.map { URLQueryItem(name: $0.key, value: $0.value) }
        if !items.isEmpty { c.queryItems = items }
        var r = URLRequest(url: c.url!, timeoutInterval: timeout)
        r.httpMethod = method
        r.setValue(core!.token(), forHTTPHeaderField: "X-Token")
        if let b = body { r.httpBody = b; r.setValue(contentType, forHTTPHeaderField: "Content-Type") }
        return r
    }

    private func run(_ r: URLRequest) async throws -> Data {
        let (data, resp) = try await URLSession.shared.data(for: r)
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        if !(200...299).contains(code) {
            let msg = (try? JSONSerialization.jsonObject(with: data) as? [String: Any])?["error"] as? String
            throw NSError(domain: "halyard", code: code, userInfo: [NSLocalizedDescriptionKey: msg ?? String(data: data, encoding: .utf8) ?? "error \(code)"])
        }
        return data
    }

    func get(_ path: String, _ query: [String: String] = [:], timeout: TimeInterval = 60) async throws -> Any {
        try JSONSerialization.jsonObject(with: try await run(request(path, query: query, timeout: timeout)))
    }

    func bytes(_ path: String, _ query: [String: String] = [:]) async throws -> Data { try await run(request(path, query: query, timeout: 120)) }

    @discardableResult
    func post(_ path: String, _ json: [String: Any] = [:], query: [String: String] = [:], timeout: TimeInterval = 60) async throws -> [String: Any] {
        let d = try await run(request(path, method: "POST", query: query, body: try JSONSerialization.data(withJSONObject: json), timeout: timeout))
        return (try? JSONSerialization.jsonObject(with: d) as? [String: Any]) ?? [:]
    }

    @discardableResult
    func postBytes(_ path: String, _ data: Data, query: [String: String] = [:]) async throws -> [String: Any] {
        let d = try await run(request(path, method: "POST", query: query, body: data, contentType: "application/octet-stream", timeout: 300))
        return (try? JSONSerialization.jsonObject(with: d) as? [String: Any]) ?? [:]
    }

    /// The send form: a json field and a file part per attachment.
    func send(_ json: [String: Any], files: [(name: String, type: String, data: Data)]) async throws -> [String: Any] {
        let boundary = "----halyard\(UUID().uuidString)"
        var body = Data()
        func w(_ s: String) { body.append(s.data(using: .utf8)!) }
        let j = String(data: try JSONSerialization.data(withJSONObject: json), encoding: .utf8)!
        w("--\(boundary)\r\nContent-Disposition: form-data; name=\"json\"\r\n\r\n\(j)\r\n")
        for f in files {
            w("--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"\(f.name.replacingOccurrences(of: "\"", with: ""))\"\r\nContent-Type: \(f.type)\r\n\r\n")
            body.append(f.data); w("\r\n")
        }
        w("--\(boundary)--\r\n")
        let d = try await run(request("/api/send", method: "POST", body: body, contentType: "multipart/form-data; boundary=\(boundary)", timeout: 300))
        return (try? JSONSerialization.jsonObject(with: d) as? [String: Any]) ?? [:]
    }

    func signPDF(_ pdf: Data, page: Int, png: Data, x: Double, y: Double, w: Double, h: Double) throws -> Data {
        var err: NSError?
        let out = HalyardMobileSignPDF(pdf, page, png, x, y, w, h, 0, &err)
        if let err = err { throw err }
        return out ?? Data()
    }

    func scanToPDF(_ pages: [Data]) throws -> Data {
        let b = HalyardMobileNewPDFBuilder()!
        pages.forEach { b.addPage($0) }
        var err: NSError?
        let out = b.bytes(&err)
        if let err = err { throw err }
        return out
    }
}
