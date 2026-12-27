import AppKit
@preconcurrency import AVFoundation
import CFNetwork
import WebKit

private let fm = FileManager.default
private let title = "学习工坊"
private let dataRoot: URL = {
    if let root = ProcessInfo.processInfo.environment["STUDYLOOM_HOME"], !root.isEmpty {
        return URL(fileURLWithPath: root, isDirectory: true)
    }
    return fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        .appendingPathComponent("StudyLoom", isDirectory: true)
}()

private func serverEnvironment() -> [String:String] {
    var env = ["HOME":fm.homeDirectoryForCurrentUser.path, "TMPDIR":fm.temporaryDirectory.path,
               "PATH":"/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin",
               "STUDYLOOM_HOME":dataRoot.path, "LANG":"en_US.UTF-8"]
    if let settings = CFNetworkCopySystemProxySettings()?.takeRetainedValue(),
       let destination = URL(string: "https://chatgpt.com"),
       let proxies = CFNetworkCopyProxiesForURL(destination as CFURL, settings).takeRetainedValue() as? [[String:Any]],
       let p = proxies.first, let kind = p[kCFProxyTypeKey as String] as? String,
       [kCFProxyTypeHTTPS as String, kCFProxyTypeHTTP as String].contains(kind),
       let host = p[kCFProxyHostNameKey as String] as? String, let port = p[kCFProxyPortNumberKey as String] as? Int,
       host.range(of: "^[a-zA-Z0-9.-]+$", options:.regularExpression) != nil, (1...65535).contains(port) {
        env["HTTPS_PROXY"] = "http://\(host):\(port)"
        env["HTTP_PROXY"] = env["HTTPS_PROXY"]
        env["NO_PROXY"] = "localhost,127.0.0.1,::1"
    }
    return env
}

@MainActor final class Workbench: NSObject, NSApplicationDelegate, NSWindowDelegate, WKUIDelegate,
                                    WKNavigationDelegate, WKScriptMessageHandlerWithReply {
    private let process = Process()
    private let input = Pipe()
    private var window: NSWindow!
    private var web: WKWebView!
    private var base: URL!
    private var pausedFrame: AVAssetImageGenerator?
    private var enteredForVideo = false
    private var enteringFullScreen = false
    private var wantsVideoOnly = false
    private var quitting = false
    private var downloads = 0

    private func launchServer() throws -> URL {
        let output = Pipe()
        process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent().appendingPathComponent("loom-engine")
        guard CommandLine.arguments.dropFirst().first != "serve",
              let engine=process.executableURL,
              fm.isExecutableFile(atPath:engine.path),
              !fm.contentsEqual(atPath:engine.path,andPath:Bundle.main.executableURL!.path)
        else {throw CocoaError(.fileReadCorruptFile)}
        process.arguments = ["serve", "--pipe", "--port", "17846"]
        process.environment = serverEnvironment()
        process.standardInput = input
        process.standardOutput = output
        process.standardError = FileHandle.nullDevice
        process.terminationHandler = { [weak self] _ in
            DispatchQueue.main.async {
                if let self, !self.quitting, self.window != nil {
                    self.failure("课程服务已退出。请重新打开学习工坊。")
                }
            }
        }
        try process.run()
        guard let line = String(data:output.fileHandleForReading.availableData,encoding:.utf8),
              let address = URL(string:line.trimmingCharacters(in:.whitespacesAndNewlines)),
              address.scheme=="http", address.host=="127.0.0.1", address.port != nil, address.path=="/"
        else { throw CocoaError(.fileReadUnknown) }
        return address
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        do { base = try launchServer() }
        catch { failure("课程服务未启动。请确认应用完整，并且本机有可用的储存空间。"); return }
        let config = WKWebViewConfiguration()
        config.mediaTypesRequiringUserActionForPlayback = []
        config.userContentController.addScriptMessageHandler(self, contentWorld:.page, name:"loom")
        #if TESTING
        config.websiteDataStore = .nonPersistent()
        #endif
        web = WKWebView(frame:.zero,configuration:config)
        web.navigationDelegate = self
        web.uiDelegate = self
        web.allowsBackForwardNavigationGestures = false
        let space = NSScreen.main?.visibleFrame.size ?? CGSize(width:1360,height:880)
        let size = CGSize(width:min(1550,space.width*0.94),height:min(980,space.height*0.91))
        window = NSWindow(contentRect:NSRect(origin:.zero,size:size),styleMask:[.titled,.closable,.miniaturizable,.resizable],
                          backing:.buffered,defer:false)
        window.isReleasedWhenClosed = false
        window.delegate = self
        window.title = title
        window.contentView = web
        window.minSize = NSSize(width:900,height:620)
        window.center()
        window.setFrameAutosaveName("StudyLoom.Main")
        window.collectionBehavior = [.fullScreenPrimary]
        menus()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps:true)
        web.load(URLRequest(url:base))
    }
    private func menus() {
        let main = NSMenu()
        func add(_ label: String) -> NSMenu {
            let item = NSMenuItem()
            main.addItem(item)
            let menu = NSMenu(title:label)
            main.setSubmenu(menu,for:item)
            return menu
        }
        let app = add(title)
        app.addItem(withTitle:"关于学习工坊",action:#selector(NSApplication.orderFrontStandardAboutPanel(_:)),keyEquivalent:"")
        app.addItem(.separator())
        app.addItem(withTitle:"隐藏学习工坊",action:#selector(NSApplication.hide(_:)),keyEquivalent:"h")
        app.addItem(withTitle:"退出学习工坊",action:#selector(NSApplication.terminate(_:)),keyEquivalent:"q")
        let edit = add("编辑")
        for (label,cmd,key) in [("撤销","undo:","z"),("重做","redo:","Z"),("剪切","cut:","x"),
                                ("复制","copy:","c"),("粘贴","paste:","v"),("全选","selectAll:","a")] {
            edit.addItem(withTitle:label,action:Selector(cmd),keyEquivalent:key)
        }
        let win = add("窗口")
        win.addItem(withTitle:"最小化",action:#selector(NSWindow.performMiniaturize(_:)),keyEquivalent:"m")
        win.addItem(withTitle:"关闭窗口",action:#selector(NSWindow.performClose(_:)),keyEquivalent:"w")
        win.addItem(withTitle:"切换全屏幕",action:#selector(NSWindow.toggleFullScreen(_:)),keyEquivalent:"f").keyEquivalentModifierMask = [.command,.control]
        NSApp.mainMenu = main
    }

    private func failure(_ message:String) {
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = message
        alert.runModal()
        NSApp.terminate(nil)
    }
    func applicationShouldTerminateAfterLastWindowClosed(_ sender:NSApplication) -> Bool { true }
    func applicationShouldTerminate(_ sender:NSApplication) -> NSApplication.TerminateReply {
        if quitting || web == nil {return .terminateNow}
        if downloads > 0 {
            let alert = NSAlert()
            alert.messageText = "还有文件正在导出"
            alert.informativeText = "退出将中断尚未完成的导出。"
            alert.addButton(withTitle:"继续导出")
            alert.addButton(withTitle:"退出")
            if alert.runModal() == .alertFirstButtonReturn {window.makeKeyAndOrderFront(nil);return .terminateCancel}
        }
        quitting = true
        var sent = false
        func finish() { if !sent { sent = true; sender.reply(toApplicationShouldTerminate:true) } }
        web.callAsyncJavaScript("video.pause();record(true);await flush();",arguments:[:],in:nil,in:.page) { _ in finish() }
        DispatchQueue.main.asyncAfter(deadline:.now()+1.8) { finish() }
        return .terminateLater
    }
    func applicationWillTerminate(_ notification:Notification) {
        quitting = true
        input.fileHandleForWriting.closeFile()
        pausedFrame?.cancelAllCGImageGeneration()
    }
    func webView(_ webView:WKWebView, runOpenPanelWith parameters:WKOpenPanelParameters,
                 initiatedByFrame frame:WKFrameInfo, completionHandler:@escaping ([URL]?) -> Void) {
        guard frame.isMainFrame && frame.request.url?.host==base.host else {completionHandler(nil);return}
        let panel = NSOpenPanel()
        panel.canChooseDirectories = parameters.allowsDirectories
        panel.canChooseFiles = !parameters.allowsDirectories
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.prompt = "导入"
        panel.beginSheetModal(for:window) { result in completionHandler(result == .OK ? panel.urls : nil) }
    }
    func webView(_ webView:WKWebView, decidePolicyFor action:WKNavigationAction, decisionHandler:@escaping (WKNavigationActionPolicy)->Void) {
        decisionHandler(action.targetFrame?.isMainFrame == true && action.request.url == base ? .allow : .cancel)
    }
    func webView(_ webView:WKWebView, didFailProvisionalNavigation navigation:WKNavigation!,withError error:Error) {
        if (error as NSError).code != NSURLErrorCancelled {failure("无法打开本机课程库。请重新启动学习工坊。")}
    }
    func webViewWebContentProcessDidTerminate(_ webView:WKWebView) {webView.reload()}

    private func showVideoOnly(_ requested:Bool) {
        wantsVideoOnly = requested
        guard !enteringFullScreen else {return}
        if requested && !window.styleMask.contains(.fullScreen) {
            enteredForVideo = true
            window.toggleFullScreen(nil)
        } else if !requested && enteredForVideo && window.styleMask.contains(.fullScreen) {
            window.toggleFullScreen(nil)
        }
    }
    func windowWillEnterFullScreen(_ notification:Notification) {enteringFullScreen = true}
    func windowDidEnterFullScreen(_ notification:Notification) {
        enteringFullScreen = false
        if enteredForVideo && !wantsVideoOnly {showVideoOnly(false)}
    }
    func windowDidFailToEnterFullScreen(_ window:NSWindow) {
        enteringFullScreen = false;enteredForVideo = false
    }
    func windowDidExitFullScreen(_ notification:Notification) {
        enteredForVideo = false;wantsVideoOnly = false
        web.evaluateJavaScript("window.dispatchEvent(new Event('course-exit-fullscreen'))")
    }
    private func preview(_ request:[String:Any],reply:@escaping (Any?,String?)->Void) {
        guard let id=request["id"] as? String, id.range(of:"^[0-9a-f]{16}$",options:.regularExpression) != nil,
              let name=request["file"] as? String, name.range(of:"^media/[0-9]{2,5}\\.mp4$",options:.regularExpression) != nil,
              let time=request["time"] as? Double, time.isFinite, time>=0, time<86400 else {reply(NSNull(),nil);return}
        let media=dataRoot.appendingPathComponent("courses/\(id)/media")
        let file=media.appendingPathComponent((name as NSString).lastPathComponent)
        guard file.resolvingSymlinksInPath().path.hasPrefix(media.resolvingSymlinksInPath().path+"/") else {reply(NSNull(),nil);return}
        pausedFrame?.cancelAllCGImageGeneration()
        let generator=AVAssetImageGenerator(asset:AVURLAsset(url:file))
        pausedFrame=generator
        generator.appliesPreferredTrackTransform=true
        generator.maximumSize=CGSize(width:1920,height:1080)
        generator.requestedTimeToleranceBefore = .zero
        generator.requestedTimeToleranceAfter = CMTime(value:1,timescale:30)
        let at=CMTime(seconds:time,preferredTimescale:600)
        generator.generateCGImagesAsynchronously(forTimes:[NSValue(time:at)]) { _,image,_,_,_ in
            let encoded=image.flatMap {
                NSBitmapImageRep(cgImage:$0).representation(using:.jpeg,properties:[.compressionFactor:0.92])?.base64EncodedString()
            }
            DispatchQueue.main.async {
                if self.pausedFrame === generator {self.pausedFrame=nil}
                if let encoded {reply("data:image/jpeg;base64,"+encoded,nil)} else {reply(NSNull(),nil)}
            }
        }
    }

    private func download(_ request:[String:Any],reply:@escaping (Any?,String?)->Void) {
        guard let path=request["path"] as? String, let name=request["name"] as? String,
              path.range(of:"^/(asset|notes|export)/[0-9a-f]{16}([/?].*)?$",options:.regularExpression) != nil,
              let url=URL(string:path,relativeTo:base)?.absoluteURL,url.host==base.host,url.port==base.port,url.scheme==base.scheme
        else {reply(nil,"无效的导出地址");return}
        let panel=NSSavePanel()
        panel.nameFieldStringValue=(name as NSString).lastPathComponent.replacingOccurrences(of:":",with:"-")
        panel.canCreateDirectories=true
        panel.beginSheetModal(for:window) { [self] result in
            guard result == .OK, let dest=panel.url else {reply(false,nil);return}
            downloads+=1
            let session=URLSession(configuration:.ephemeral)
            session.downloadTask(with:url) { temp,response,error in
                var success=false
                if error == nil, let temp, (response as? HTTPURLResponse)?.statusCode==200 {
                    let stage=dest.deletingLastPathComponent().appendingPathComponent(".studyloom-"+UUID().uuidString)
                    do {
                        try fm.moveItem(at:temp,to:stage)
                        if fm.fileExists(atPath:dest.path) { _ = try fm.replaceItemAt(dest,withItemAt:stage) }
                        else { try fm.moveItem(at:stage,to:dest) }
                        success=true
                    } catch { try? fm.removeItem(at:stage) }
                }
                let ok=success
                DispatchQueue.main.async {
                    self.downloads-=1
                    reply(ok,ok ? nil : "保存失败")
                }
            }.resume()
            session.finishTasksAndInvalidate()
        }
    }
    func userContentController(_ userContentController:WKUserContentController, didReceive message:WKScriptMessage,
                               replyHandler:@escaping (Any?,String?)->Void) {
        guard message.frameInfo.isMainFrame, message.frameInfo.securityOrigin.host==base.host,
              message.frameInfo.securityOrigin.port==base.port, message.frameInfo.securityOrigin.protocol=="http",
              let data=message.body as? [String:Any], let op=data["op"] as? String
        else {replyHandler(nil,"无效请求");return}
        switch op {
        case "copy":
            if let text=data["text"] as? String {
                NSPasteboard.general.clearContents()
                replyHandler(NSPasteboard.general.setString(text,forType:.string),nil)
            } else {replyHandler(false,nil)}
        case "fullscreen":showVideoOnly(data["value"] as? Bool == true);replyHandler(true,nil)
        case "preview":preview(data,reply:replyHandler)
        case "download":download(data,reply:replyHandler)
        default:replyHandler(nil,"不支持的操作")
        }
    }

    #if TESTING
    func webView(_ webView:WKWebView, didFinish navigation:WKNavigation!) {
        guard let test=Bundle.main.url(forResource:"integration",withExtension:"js"),
              let js=try? String(contentsOf:test,encoding:.utf8) else {exit(2)}
        webView.callAsyncJavaScript(js,arguments:[:],in:nil,in:.page) { [self] result in
            switch result {
            case .success(let value):print(value as? String ?? "NO RESULT")
            case .failure(let e):print("WebKit failure",(e as NSError).code)
            }
            fflush(stdout)
            NSApp.terminate(self)
        }
    }
    #endif
}

if CommandLine.arguments.dropFirst().first == "serve" {exit(2)}
MainActor.assumeIsolated {
    let app=NSApplication.shared
    let delegate=Workbench()
    app.setActivationPolicy(.regular)
    app.delegate=delegate
    withExtendedLifetime(delegate) {app.run()}
}
