import AppKit
import Foundation

// Use a named, isolated board even when the app cannot be launched.
guard CommandLine.arguments.count == 2 else {
    fatalError("Usage: swift smoke.swift /path/to/PlainDrop.app")
}
let name = "PlainDrop.Test.\(UUID().uuidString)"
let board = NSPasteboard(name: NSPasteboard.Name(name))
let richText = NSPasteboard.PasteboardType.html

func seed(_ types: [NSPasteboard.PasteboardType: String]) throws -> Int {
    let item = NSPasteboardItem()
    for (type, value) in types {
        guard item.setData(Data(value.utf8), forType: type) else { throw TestFailure.seed }
    }
    board.clearContents()
    guard board.writeObjects([item]) else { throw TestFailure.seed }
    return board.changeCount
}
enum TestFailure: Error { case seed, startup, rich, image, sensitive, plain, loop, resource }

func sample(_ pid: Int32) throws -> String {
    let ps = Process()
    let output = Pipe()
    ps.executableURL = URL(fileURLWithPath: "/bin/ps")
    ps.arguments = ["-p", String(pid), "-o", "pid=,rss=,time=,%cpu="]
    ps.standardOutput = output
    try ps.run()
    let data = output.fileHandleForReading.readDataToEndOfFile()
    ps.waitUntilExit()
    guard ps.terminationStatus == 0 else { throw TestFailure.resource }
    return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
}

func test() throws {
    defer { board.releaseGlobally() }
    let original = try seed([.string: "startup", richText: "<b>startup</b>"])
    let app = Process()
    app.executableURL = URL(fileURLWithPath: CommandLine.arguments[1])
        .appendingPathComponent("Contents/MacOS/PlainDrop")
    app.arguments = ["--private-pasteboard", name]
    try app.run()
    defer {
        if app.isRunning { app.terminate() }
        app.waitUntilExit()
    }
    Thread.sleep(forTimeInterval: 1.5)
    guard app.isRunning, board.changeCount == original else { throw TestFailure.startup }

    let newCopy = try seed([.string: "你好 📋", richText: "<b>你好 📋</b>"])
    let deadline = Date().addingTimeInterval(3)
    while board.changeCount == newCopy && Date() < deadline {
        Thread.sleep(forTimeInterval: 0.04)
    }
    guard board.changeCount != newCopy, board.string(forType: .string) == "你好 📋",
          board.pasteboardItems?.first?.types == [.string] else { throw TestFailure.rich }
    let rewritten = board.changeCount
    Thread.sleep(forTimeInterval: 0.8)
    guard board.changeCount == rewritten else { throw TestFailure.loop }

    let image = try seed([.string: "caption", richText: "<b>caption</b>", .png: "fixture"])
    Thread.sleep(forTimeInterval: 0.6)
    guard board.changeCount == image else { throw TestFailure.image }
    let concealed = NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType")
    let secret = try seed([.string: "synthetic secret", richText: "<b>synthetic secret</b>", concealed: ""])
    Thread.sleep(forTimeInterval: 0.6)
    guard board.changeCount == secret else { throw TestFailure.sensitive }
    let plain = try seed([.string: "https://example.test/?utm_source=fixture"])
    Thread.sleep(forTimeInterval: 0.6)
    guard board.changeCount == plain else { throw TestFailure.plain }

    print("PID RSS(KiB) CPU-time %CPU")
    print(try sample(app.processIdentifier))
    Thread.sleep(forTimeInterval: 15)
    print(try sample(app.processIdentifier))
    guard board.changeCount == plain else { throw TestFailure.loop }
    print("Private-board smoke test passed")
}
try test()
