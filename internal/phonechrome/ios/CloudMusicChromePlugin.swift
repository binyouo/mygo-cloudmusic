import UIKit

/// MyGo iOS plugin ("cloudmusic_chrome") that mounts native iOS 26 Liquid Glass
/// top/bottom chrome above the main Metal SurfaceWindow, hosts the 120Hz
/// interactive Now Playing transition over a dedicated secondary SurfaceWindow,
/// presents native Liquid Glass menus & share sheets, and displays top-level
/// floating glass toasts.
final class CloudMusicChromePlugin: MyGoPlugin {
    private static let pluginID = "cloudmusic_chrome"

    private var mainWindowID = 0
    private var npWindowID = 0
    private var mounted = false

    private let chromeOverlay = PassthroughView()
    private let surfacesOverlay = PhoneGlassSurfacesOverlayView()
    private let libraryOverlay = PhoneGlassLibraryOverlayView()
    private let topBarView = PhoneGlassTopBarView()
    private let dockView = PhoneGlassDockView()
    private let transitionHost = NowPlayingTransitionHost()
    private let menuPresenter = PhoneGlassMenuPresenter()
    private let modalPresenter = PhoneGlassModalPresenter()
    private let toastView = PhoneGlassToastView()

    private var lastTrack: PhoneGlassDockView.TrackModel?
    private var lastDock: PhoneGlassDockView.DockModel?
    private var lastTopBar: PhoneGlassTopBarView.State?
    private var lastPlayer: NowPlayingTransitionHost.PlayerModel?
    private var lastLibrary: PhoneGlassLibraryOverlayView.State?
    private var lastSurfaces: PhoneGlassSurfacesOverlayView.State?

    private var accessibilityObservers: [NSObjectProtocol] = []

    init() {
        wireCallbacks()
        let nc = NotificationCenter.default
        for name in [
            UIAccessibility.reduceTransparencyStatusDidChangeNotification,
            UIAccessibility.reduceMotionStatusDidChangeNotification,
            UIAccessibility.darkerSystemColorsStatusDidChangeNotification,
        ] {
            accessibilityObservers.append(
                nc.addObserver(forName: name, object: nil, queue: .main) { [weak self] _ in
                    self?.refreshForAccessibility()
                }
            )
        }
    }

    deinit {
        for o in accessibilityObservers { NotificationCenter.default.removeObserver(o) }
    }

    private func wireCallbacks() {
        dockView.onSelectTab = { idx in
            Self.emit(["type": "tabSelected", "tab": idx])
        }
        dockView.onTapSearch = {
            Self.emit(["type": "searchTapped"])
        }
        dockView.onTapSortToTop = {
            Self.emit(["type": "sortToTop"])
        }
        dockView.onTapSortToEnd = {
            Self.emit(["type": "sortToEnd"])
        }
        dockView.onTapPlayPause = {
            Self.emit(["type": "miniPlay"])
        }
        dockView.onTapNext = {
            Self.emit(["type": "miniNext"])
        }
        dockView.onSwipeSkip = { dir in
            Self.emit(["type": dir > 0 ? "miniNext" : "miniPrev"])
        }
        dockView.onInlineChanged = { inline in
            Self.emit(["type": "dockInline", "inline": inline])
        }
        dockView.onArtworkLoaded = { [weak self] trackId, img in
            self?.transitionHost.updateArtwork(trackId: trackId, image: img)
        }
        dockView.onRequestOpenPlayer = { [weak self] in
            Self.emit(["type": "playerOpenRequested"])
            self?.transitionHost.open(animated: true)
        }
        dockView.onInteractivePullBegan = { [weak self] in
            Self.emit(["type": "playerOpenRequested"])
            self?.transitionHost.beginInteractiveOpen()
        }
        dockView.onInteractivePullChanged = { [weak self] pullUp in
            self?.transitionHost.updateInteractiveOpen(pullUp: pullUp)
        }
        dockView.onInteractivePullEnded = { [weak self] pullUp, vel in
            self?.transitionHost.endInteractiveOpen(pullUp: pullUp, upwardVelocity: vel)
        }

        topBarView.onBack = {
            Self.emit(["type": "backTapped"])
        }
        topBarView.onPlaylistSearch = {
            Self.emit(["type": "playlistSearch"])
        }
        topBarView.onPlaylistMore = { anchor in
            Self.emit([
                "type": "playlistMore",
                "anchor": [
                    "x": Double(anchor.minX),
                    "y": Double(anchor.minY),
                    "w": Double(anchor.width),
                    "h": Double(anchor.height),
                ],
            ])
        }
        topBarView.onMenuAction = { actionId in
            Self.emit(["type": "menuAction", "actionId": actionId])
        }
        topBarView.onReadAll = {
            Self.emit(["type": "readAll"])
        }
        topBarView.onInbox = {
            Self.emit(["type": "inboxTapped"])
        }
        topBarView.onSettings = {
            Self.emit(["type": "settingsTapped"])
        }
        topBarView.onPeerProfile = {
            Self.emit(["type": "peerProfile"])
        }
        topBarView.onSegmentSelected = { idx in
            Self.emit(["type": "topSegmentSelected", "tab": idx])
        }
        topBarView.onSortCancel = {
            Self.emit(["type": "sortCancel"])
        }
        topBarView.onSortDone = {
            Self.emit(["type": "sortDone"])
        }

        libraryOverlay.onOpenLiked = {
            Self.emit(["type": "libraryOpenLiked"])
        }
        libraryOverlay.onHeartMode = {
            Self.emit(["type": "libraryHeartMode"])
        }
        libraryOverlay.onSelectTab = { idx in
            Self.emit(["type": "libraryTabSelected", "tab": idx])
        }
        libraryOverlay.onToggleGrid = {
            Self.emit(["type": "libraryToggleGrid"])
        }
        libraryOverlay.onNewPlaylist = {
            Self.emit(["type": "libraryNewPlaylist"])
        }

        transitionHost.onTransitionPhase = { phase, progress in
            Self.emit(["type": "playerTransition", "phase": phase, "progress": Double(progress)])
        }
        transitionHost.glassOverlay.onLike = {
            Self.emit(["type": "playerLike"])
        }
        transitionHost.glassOverlay.onMore = { anchor in
            Self.emit([
                "type": "playerMore",
                "anchor": [
                    "x": Double(anchor.minX),
                    "y": Double(anchor.minY),
                    "w": Double(anchor.width),
                    "h": Double(anchor.height),
                ],
            ])
        }
        transitionHost.glassOverlay.onMenuAction = { actionId in
            Self.emit(["type": "menuAction", "actionId": actionId])
        }
        transitionHost.glassOverlay.onToggleLyrics = {
            Self.emit(["type": "playerToggleLyrics"])
        }
        transitionHost.glassOverlay.onOpenComments = {
            Self.emit(["type": "playerOpenComments"])
        }
        transitionHost.glassOverlay.onOpenQueue = {
            Self.emit(["type": "playerOpenQueue"])
        }

        menuPresenter.onAction = { actionId in
            Self.emit(["type": "menuAction", "actionId": actionId])
        }

        surfacesOverlay.onAction = { actionId, anchor in
            Self.emit([
                "type": "surfaceAction",
                "actionId": actionId,
                "anchor": [
                    "x": Double(anchor.minX),
                    "y": Double(anchor.minY),
                    "w": Double(anchor.width),
                    "h": Double(anchor.height),
                ],
            ])
        }

        modalPresenter.onPromptSubmit = { actionId, text in
            Self.emit(["type": "promptSubmitted", "actionId": actionId, "text": text])
        }
        modalPresenter.onConfirmAccept = { actionId in
            Self.emit(["type": "confirmAccepted", "actionId": actionId])
        }
        modalPresenter.onDialogCancel = { actionId in
            Self.emit(["type": "dialogCancelled", "actionId": actionId])
        }
        modalPresenter.onTextSheetClosed = {
            Self.emit(["type": "textSheetClosed"])
        }
    }

    private static func emit(_ payload: [String: Any]) {
        PluginHost.emit(pluginID, "event", payload)
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "attach":
            mainWindowID = args["mainWindowId"] as? Int ?? 0
            npWindowID = args["npWindowId"] as? Int ?? 0
            ensureMounted(force: true)
            reply(.success(nil))

        case "sync":
            ensureMounted(force: false)
            applySnapshot(args)
            reply(.success(nil))

        case "setArtwork":
            let key = args["key"] as? String ?? ""
            let b64 = args["b64"] as? String ?? ""
            ChromeArtworkCache.shared.storeBase64(b64, key: key) { [weak self] _ in
                self?.dockView.reloadArtworkIfMatching(key: key)
            }
            reply(.success(nil))

        case "openPlayer":
            ensureMounted(force: false)
            let animated = args["animated"] as? Bool ?? true
            transitionHost.open(animated: animated)
            reply(.success(nil))

        case "closePlayer":
            ensureMounted(force: false)
            let animated = args["animated"] as? Bool ?? true
            transitionHost.close(animated: animated)
            reply(.success(nil))

        case "setInline":
            ensureMounted(force: false)
            var d = dockView.dock
            d.inline = args["inline"] as? Bool ?? false
            dockView.apply(dock: d, track: dockView.track)
            reply(.success(nil))

        case "presentMenu":
            ensureMounted(force: false)
            if let spec = NativeMenuSpec.parse(args["menu"]) {
                let anchor = parseRect(args["anchor"])
                let dark = args["dark"] as? Bool ?? false
                let reduceTrans = UIAccessibility.isReduceTransparencyEnabled
                menuPresenter.present(spec: spec, anchor: anchor, dark: dark, reduceTransparency: reduceTrans)
            }
            reply(.success(nil))

        case "showToast":
            ensureMounted(force: false)
            let text = args["text"] as? String ?? ""
            let dark = args["dark"] as? Bool ?? false
            toastView.show(text: text, dark: dark)
            reply(.success(nil))

        case "shareText":
            ensureMounted(force: false)
            let text = args["text"] as? String ?? ""
            if !text.isEmpty {
                let anchor = parseRect(args["anchor"])
                let vc = UIActivityViewController(activityItems: [text], applicationActivities: nil)
                if let pop = vc.popoverPresentationController {
                    pop.sourceView = Host.shared.root.view
                    pop.sourceRect = anchor.width > 0 ? anchor : CGRect(x: UIScreen.main.bounds.midX, y: UIScreen.main.bounds.midY, width: 1, height: 1)
                }
                PluginHost.present(vc)
            }
            reply(.success(nil))

        case "presentTextPrompt":
            ensureMounted(force: false)
            modalPresenter.presentTextPrompt(
                id: args["id"] as? String ?? "",
                title: args["title"] as? String ?? "",
                message: args["message"] as? String ?? "",
                placeholder: args["placeholder"] as? String ?? "",
                initial: args["initial"] as? String ?? "",
                confirmTitle: args["confirmTitle"] as? String ?? "确定",
                dark: args["dark"] as? Bool ?? false
            )
            reply(.success(nil))

        case "presentConfirm":
            ensureMounted(force: false)
            modalPresenter.presentConfirm(
                id: args["id"] as? String ?? "",
                title: args["title"] as? String ?? "",
                message: args["message"] as? String ?? "",
                confirmTitle: args["confirmTitle"] as? String ?? "确定",
                destructive: args["destructive"] as? Bool ?? false,
                dark: args["dark"] as? Bool ?? false
            )
            reply(.success(nil))

        case "presentTextSheet":
            ensureMounted(force: false)
            modalPresenter.presentTextSheet(
                title: args["title"] as? String ?? "",
                subtitle: args["subtitle"] as? String ?? "",
                body: args["body"] as? String ?? "",
                dark: args["dark"] as? Bool ?? false
            )
            reply(.success(nil))

        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    private func ensureMounted(force: Bool) {
        guard mainWindowID != 0,
              let mainSurface = Host.shared.windows[mainWindowID] as? SurfaceWindow,
              let rootView = Host.shared.root.view else {
            return
        }
        let mainWC = Navigation.shared.controller(mainSurface)
        guard let chromeHost = mainWC.view else { return }
        let underlayContainer = mainWC.navigationController?.view ?? chromeHost

        let needsChromeMount = force || !mounted || chromeOverlay.superview !== chromeHost
        if needsChromeMount {
            chromeOverlay.removeFromSuperview()
            chromeOverlay.frame = chromeHost.bounds
            chromeOverlay.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            chromeHost.addSubview(chromeOverlay)

            if surfacesOverlay.superview !== chromeOverlay {
                surfacesOverlay.frame = chromeOverlay.bounds
                surfacesOverlay.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeOverlay.addSubview(surfacesOverlay)
            }
            surfacesOverlay.scrollTarget = mainSurface
            if libraryOverlay.superview !== chromeOverlay {
                libraryOverlay.frame = chromeOverlay.bounds
                libraryOverlay.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeOverlay.addSubview(libraryOverlay)
            }
            libraryOverlay.scrollTarget = mainSurface
            if topBarView.superview !== chromeOverlay {
                topBarView.frame = chromeOverlay.bounds
                topBarView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeOverlay.addSubview(topBarView)
            }
            if dockView.superview !== chromeOverlay {
                dockView.frame = chromeOverlay.bounds
                dockView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeOverlay.addSubview(dockView)
            }
            chromeOverlay.sendSubviewToBack(libraryOverlay)
            chromeOverlay.sendSubviewToBack(surfacesOverlay)
            chromeHost.bringSubviewToFront(chromeOverlay)
        }

        let needsRootMount = force || !mounted || transitionHost.superview !== rootView || menuPresenter.superview !== rootView || toastView.superview !== rootView
        if needsRootMount {
            if transitionHost.superview !== rootView {
                transitionHost.removeFromSuperview()
                transitionHost.frame = rootView.bounds
                transitionHost.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                rootView.addSubview(transitionHost)
            }
            if menuPresenter.superview !== rootView {
                menuPresenter.removeFromSuperview()
                menuPresenter.frame = rootView.bounds
                menuPresenter.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                rootView.addSubview(menuPresenter)
            }
            if toastView.superview !== rootView {
                toastView.removeFromSuperview()
                toastView.frame = rootView.bounds
                toastView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                rootView.addSubview(toastView)
            }
            rootView.bringSubviewToFront(transitionHost)
            rootView.bringSubviewToFront(menuPresenter)
            rootView.bringSubviewToFront(toastView)
        }

        if force || !mounted {
            let npSurface = npWindowID != 0 ? (Host.shared.windows[npWindowID] as? SurfaceWindow) : nil
            transitionHost.configure(underlay: underlayContainer, dock: dockView, npSurface: npSurface)
            mounted = true
        }
    }

    private func refreshForAccessibility() {
        dockView.refreshForAccessibility()
        topBarView.refreshForAccessibility()
        libraryOverlay.refreshForAccessibility()
        surfacesOverlay.refreshForAccessibility()
        transitionHost.refreshForAccessibility()
        menuPresenter.refreshForAccessibility()
        toastView.refreshForAccessibility()
    }

    private func applySnapshot(_ args: [String: Any]) {
        let trackDict = args["track"] as? [String: Any] ?? [:]
        var track = PhoneGlassDockView.TrackModel()
        track.trackId = (trackDict["trackId"] as? NSNumber)?.int64Value ?? 0
        track.title = trackDict["title"] as? String ?? ""
        track.coverUrl = trackDict["coverUrl"] as? String ?? ""
        track.coverKey = trackDict["coverKey"] as? String ?? ""
        track.playing = trackDict["playing"] as? Bool ?? false
        track.loading = trackDict["loading"] as? Bool ?? false
        track.hasTrack = trackDict["hasTrack"] as? Bool ?? false
        track.backdropTopHex = trackDict["backdropTopHex"] as? String ?? "#24242c"
        track.backdropBotHex = trackDict["backdropBotHex"] as? String ?? "#141418"

        let dockDict = args["dock"] as? [String: Any] ?? [:]
        var dock = PhoneGlassDockView.DockModel()
        dock.visible = dockDict["visible"] as? Bool ?? true
        dock.activeTab = (dockDict["activeTab"] as? NSNumber)?.intValue ?? 0
        dock.searchActive = dockDict["searchActive"] as? Bool ?? false
        dock.inline = dockDict["inline"] as? Bool ?? false
        dock.sorting = dockDict["sorting"] as? Bool ?? false
        dock.sortSelected = dockDict["sortSelected"] as? Bool ?? false
        dock.sortSending = dockDict["sortSending"] as? Bool ?? false
        dock.dark = dockDict["dark"] as? Bool ?? false
        dock.accentHex = dockDict["accentHex"] as? String ?? "#e03131"
        dock.wide = dockDict["wide"] as? Bool ?? false
        dock.reduceMotion = dockDict["reduceMotion"] as? Bool ?? false
        dock.reduceTransparency = dockDict["reduceTransparency"] as? Bool ?? false
        dock.highContrast = dockDict["highContrast"] as? Bool ?? false

        let topDict = args["topBar"] as? [String: Any] ?? [:]
        var top = PhoneGlassTopBarView.State()
        top.visible = topDict["visible"] as? Bool ?? false
        top.onDark = topDict["onDark"] as? Bool ?? false
        top.sorting = topDict["sorting"] as? Bool ?? false
        top.sortSending = topDict["sortSending"] as? Bool ?? false
        top.backTitle = topDict["backTitle"] as? String ?? ""
        top.rightKind = topDict["rightKind"] as? String ?? ""
        top.rightDisabled = topDict["rightDisabled"] as? Bool ?? false
        top.rightLabel = topDict["rightLabel"] as? String ?? ""
        top.inboxBadge = (topDict["inboxBadge"] as? NSNumber)?.intValue ?? 0
        top.swipeProgress = CGFloat((topDict["swipeProgress"] as? NSNumber)?.doubleValue ?? 0)
        top.rightMenu = NativeMenuSpec.parse(topDict["rightMenu"])
        top.segmentItems = topDict["segmentItems"] as? [String] ?? []
        if let rawBadges = topDict["segmentBadges"] as? [Any] {
            top.segmentBadges = rawBadges.map { ($0 as? NSNumber)?.intValue ?? 0 }
        }
        top.segmentSelected = (topDict["segmentSelected"] as? NSNumber)?.intValue ?? 0
        top.dark = topDict["dark"] as? Bool ?? false
        top.accentHex = topDict["accentHex"] as? String ?? "#e03131"
        top.reduceMotion = topDict["reduceMotion"] as? Bool ?? false
        top.reduceTransparency = topDict["reduceTransparency"] as? Bool ?? false
        top.highContrast = topDict["highContrast"] as? Bool ?? false

        let plDict = args["player"] as? [String: Any] ?? [:]
        var pl = NowPlayingTransitionHost.PlayerModel()
        pl.expanded = plDict["expanded"] as? Bool ?? false
        pl.lyricsOpen = plDict["lyricsOpen"] as? Bool ?? false
        pl.modalOpen = plDict["modalOpen"] as? Bool ?? false
        pl.wide = plDict["wide"] as? Bool ?? false
        pl.retroStyle = plDict["retroStyle"] as? Bool ?? false
        pl.canLike = plDict["canLike"] as? Bool ?? true
        pl.liked = plDict["liked"] as? Bool ?? false
        pl.hasLyrics = plDict["hasLyrics"] as? Bool ?? true
        pl.isPodcast = plDict["isPodcast"] as? Bool ?? false
        pl.hasComments = plDict["hasComments"] as? Bool ?? true
        pl.commentCount = plDict["commentCount"] as? String ?? ""
        pl.queueOpen = plDict["queueOpen"] as? Bool ?? false
        pl.accentHex = plDict["accentHex"] as? String ?? "#e03131"
        pl.reduceMotion = plDict["reduceMotion"] as? Bool ?? false
        pl.reduceTransparency = plDict["reduceTransparency"] as? Bool ?? false
        pl.highContrast = plDict["highContrast"] as? Bool ?? false
        pl.coverRect = parseRect(plDict["coverRect"])
        pl.coverThumb = plDict["coverThumb"] as? Bool ?? false
        pl.coverVisible = plDict["coverVisible"] as? Bool ?? false
        pl.likeRect = parseRect(plDict["likeRect"])
        pl.moreRect = parseRect(plDict["moreRect"])
        pl.actionsRect = parseRect(plDict["actionsRect"])
        pl.scrubberTopY = CGFloat((plDict["scrubberTopY"] as? NSNumber)?.doubleValue ?? 0)
        pl.moreMenu = NativeMenuSpec.parse(plDict["moreMenu"])

        let libDict = args["library"] as? [String: Any] ?? [:]
        var lib = PhoneGlassLibraryOverlayView.State()
        lib.visible = libDict["visible"] as? Bool ?? false
        lib.likedVisible = libDict["likedVisible"] as? Bool ?? false
        lib.likedId = (libDict["likedId"] as? NSNumber)?.int64Value ?? 0
        lib.likedCount = (libDict["likedCount"] as? NSNumber)?.intValue ?? 0
        lib.heartActive = libDict["heartActive"] as? Bool ?? false
        lib.heartStarting = libDict["heartStarting"] as? Bool ?? false
        lib.heartLabel = libDict["heartLabel"] as? String ?? "心动模式"
        lib.likedRect = parseRect(libDict["likedRect"])
        lib.tabsVisible = libDict["tabsVisible"] as? Bool ?? false
        lib.tabsSelected = (libDict["tabsSelected"] as? NSNumber)?.intValue ?? 0
        lib.createdCount = (libDict["createdCount"] as? NSNumber)?.intValue ?? 0
        lib.savedCount = (libDict["savedCount"] as? NSNumber)?.intValue ?? 0
        lib.gridMode = libDict["gridMode"] as? Bool ?? false
        lib.tabsRect = parseRect(libDict["tabsRect"])
        lib.dark = libDict["dark"] as? Bool ?? false
        lib.accentHex = libDict["accentHex"] as? String ?? "#e03131"
        lib.reduceMotion = libDict["reduceMotion"] as? Bool ?? false
        lib.reduceTransparency = libDict["reduceTransparency"] as? Bool ?? false
        lib.highContrast = libDict["highContrast"] as? Bool ?? false

        let surfDict = args["surfaces"] as? [String: Any] ?? [:]
        var surf = PhoneGlassSurfacesOverlayView.State()
        surf.visible = surfDict["visible"] as? Bool ?? false
        surf.dark = surfDict["dark"] as? Bool ?? false
        surf.accentHex = surfDict["accentHex"] as? String ?? "#e03131"
        surf.reduceMotion = surfDict["reduceMotion"] as? Bool ?? false
        surf.reduceTransparency = surfDict["reduceTransparency"] as? Bool ?? false
        surf.highContrast = surfDict["highContrast"] as? Bool ?? false
        if let rawItems = surfDict["items"] as? [[String: Any]] {
            surf.items = rawItems.map { d in
                var actions: [PhoneGlassSurfacesOverlayView.Action] = []
                if let rawActs = d["actions"] as? [[String: Any]] {
                    actions = rawActs.map { a in
                        PhoneGlassSurfacesOverlayView.Action(
                            id: a["id"] as? String ?? "",
                            symbol: a["symbol"] as? String ?? "",
                            label: a["label"] as? String ?? "",
                            disabled: a["disabled"] as? Bool ?? false
                        )
                    }
                }
                return PhoneGlassSurfacesOverlayView.Item(
                    id: d["id"] as? String ?? "",
                    kind: d["kind"] as? String ?? "pill",
                    rect: parseRect(d["rect"]),
                    radius: CGFloat((d["radius"] as? NSNumber)?.doubleValue ?? 16),
                    onDark: d["onDark"] as? Bool ?? false,
                    symbol: d["symbol"] as? String ?? "",
                    label: d["label"] as? String ?? "",
                    disabled: d["disabled"] as? Bool ?? false,
                    actions: actions
                )
            }
        }

        // Dispatch per-section diffs so unrelated state updates never poke untouched glass views.
        let trackChanged = lastTrack != track
        if trackChanged || lastDock != dock {
            dockView.apply(dock: dock, track: track)
        }
        if lastTopBar != top {
            topBarView.apply(top)
        }
        if lastLibrary != lib {
            libraryOverlay.apply(lib)
        }
        if lastSurfaces != surf {
            surfacesOverlay.apply(surf)
        }
        if trackChanged || lastPlayer != pl {
            transitionHost.apply(player: pl, track: track)
        }
        lastTrack = track
        lastDock = dock
        lastTopBar = top
        lastPlayer = pl
        lastLibrary = lib
        lastSurfaces = surf
    }

    private func parseRect(_ raw: Any?) -> CGRect {
        guard let d = raw as? [String: Any] else { return .zero }
        let x = (d["x"] as? NSNumber)?.doubleValue ?? 0
        let y = (d["y"] as? NSNumber)?.doubleValue ?? 0
        let w = (d["w"] as? NSNumber)?.doubleValue ?? 0
        let h = (d["h"] as? NSNumber)?.doubleValue ?? 0
        return CGRect(x: x, y: y, width: w, height: h)
    }
}
