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
    private var prevWindowID = 0
    private var mounted = false

    private let swipeBackHost = PhoneSwipeBackHost()
    private let previewSurfacesOverlay = PhoneGlassSurfacesOverlayView(isPreview: true)
    private let surfacesOverlay = PhoneGlassSurfacesOverlayView()
    private let previewLibraryOverlay = PhoneGlassLibraryOverlayView(isPreview: true)
    private let libraryOverlay = PhoneGlassLibraryOverlayView()
    private let previewTopBarView = PhoneGlassTopBarView(isPreview: true)
    private let topBarView = PhoneGlassTopBarView()
    private let dockView = PhoneGlassDockView()
    private let settingsDrawer = PhoneSettingsDrawerView()
    private let transitionHost = NowPlayingTransitionHost()
    private let menuPresenter = PhoneGlassMenuPresenter()
    private let modalPresenter = PhoneGlassModalPresenter()
    private let toastView = PhoneGlassToastView()

    private var lastTrack: PhoneGlassDockView.TrackModel?
    private var lastDock: PhoneGlassDockView.DockModel?
    private var lastTopBar: PhoneGlassTopBarView.State?
    private var lastPreviewTopBar: PhoneGlassTopBarView.State?
    private var lastPlayer: NowPlayingTransitionHost.PlayerModel?
    private var lastLibrary: PhoneGlassLibraryOverlayView.State?
    private var lastPreviewLibrary: PhoneGlassLibraryOverlayView.State?
    private var lastSurfaces: PhoneGlassSurfacesOverlayView.State?
    private var lastPreviewSurfaces: PhoneGlassSurfacesOverlayView.State?
    private var lastSwipeBack: PhoneSwipeBackHost.State?
    private var lastSettingsDrawer: PhoneSettingsDrawerView.State?
    private var libraryLastScrollY: CGFloat = 0
    private var libraryDockInline = false
    private var libraryScrollAccum: CGFloat = 0
    private var pendingFrontTopBar: PhoneGlassTopBarView.State?
    private var pendingFrontLibrary: PhoneGlassLibraryOverlayView.State?
    private var pendingFrontSurfaces: PhoneGlassSurfacesOverlayView.State?
    private var pendingPreviewTopBar: PhoneGlassTopBarView.State?
    private var pendingPreviewLibrary: PhoneGlassLibraryOverlayView.State?
    private var pendingPreviewSurfaces: PhoneGlassSurfacesOverlayView.State?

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
        dockView.onSelectTab = { [weak self] idx in
            if let self, idx == 3, self.lastDock?.activeTab == 3, !(self.lastSwipeBack?.enabled ?? false) {
                self.libraryOverlay.scrollToTop(animated: true)
            }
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

        topBarView.onBack = { [weak self] in
            if self?.swipeBackHost.popAnimated() == true {
                return
            }
            Self.emit(["type": "backTapped"])
        }
        topBarView.onDrawerMenu = { [weak self] in
            self?.settingsDrawer.open(animated: true)
        }
        swipeBackHost.onCommit = {
            Self.emit(["type": "swipeBackCommit"])
        }
        swipeBackHost.onCancel = {
            Self.emit(["type": "swipeBackCancel"])
        }
        swipeBackHost.onEnterHandoff = { [weak self] in
            self?.flushPendingFrontOverlays(immediate: true)
        }
        swipeBackHost.onGestureSettled = { [weak self] in
            self?.flushPendingFrontOverlays(immediate: true)
            self?.flushPendingPreviewOverlays()
            Self.emit(["type": "swipeBackSettled"])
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

        libraryOverlay.onProfileTapped = {
            Self.emit(["type": "libraryProfileTapped"])
        }
        libraryOverlay.onLoginTapped = {
            Self.emit(["type": "libraryLoginTapped"])
        }
        libraryOverlay.onQuickAction = { actionId in
            Self.emit(["type": "libraryQuickAction", "actionId": actionId])
        }
        libraryOverlay.onLikedTapped = {
            Self.emit(["type": "libraryLikedTapped"])
        }
        libraryOverlay.onHeartModeTapped = {
            Self.emit(["type": "libraryHeartModeTapped"])
        }
        libraryOverlay.onRankTapped = {
            Self.emit(["type": "libraryRankTapped"])
        }
        libraryOverlay.onSelectTab = { idx in
            Self.emit(["type": "libraryTabSelected", "tab": idx])
        }
        libraryOverlay.onNewPlaylist = {
            Self.emit(["type": "libraryNewPlaylist"])
        }
        libraryOverlay.onPlaylistTapped = { id in
            Self.emit(["type": "libraryPlaylistTapped", "id": id])
        }
        libraryOverlay.onPlaylistMore = { id, anchor in
            Self.emit([
                "type": "libraryPlaylistMore",
                "id": id,
                "anchor": [
                    "x": Double(anchor.minX),
                    "y": Double(anchor.minY),
                    "w": Double(anchor.width),
                    "h": Double(anchor.height),
                ],
            ])
        }
        libraryOverlay.onAlbumTapped = { id in
            Self.emit(["type": "libraryAlbumTapped", "id": id])
        }
        libraryOverlay.onScrollMetricsChanged = { [weak self] offsetY, maxY in
            self?.handleNativeLibraryScroll(offsetY: offsetY, maxY: maxY)
        }

        settingsDrawer.shouldDeferEdgeSwipe = { [weak self] in
            guard let self else { return true }
            if self.swipeBackHost.isFreezeFrontOverlays { return true }
            if self.lastSwipeBack?.enabled == true { return true }
            if self.lastPlayer?.expanded == true { return true }
            return false
        }
        settingsDrawer.onProgressChanged = { [weak self] p in
            guard let self else { return }
            let tx = (self.lastSettingsDrawer?.reduceMotion ?? false) ? 0 : p * 44
            let xform = tx > 0.01 ? CGAffineTransform(translationX: tx, y: 0) : .identity
            self.swipeBackHost.transform = xform
            self.dockView.transform = xform
        }
        settingsDrawer.onProfileTapped = {
            Self.emit(["type": "drawerProfileTapped"])
        }
        settingsDrawer.onOpened = {
            Self.emit(["type": "settingsDrawerOpened"])
        }
        settingsDrawer.onSettingsTapped = {
            Self.emit(["type": "settingsTapped"])
        }
        settingsDrawer.onInboxTapped = {
            Self.emit(["type": "drawerInboxTapped"])
        }
        settingsDrawer.onSettingChanged = { key, strVal, boolVal, intVal in
            Self.emit([
                "type": "drawerSettingChanged",
                "actionId": key,
                "text": strVal,
                "inline": boolVal,
                "tab": intVal,
            ])
        }
        settingsDrawer.onSignOutTapped = {
            Self.emit(["type": "drawerSignOut"])
        }
        settingsDrawer.onLoginTapped = {
            Self.emit(["type": "drawerLogin"])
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
            prevWindowID = args["prevWindowId"] as? Int ?? 0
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

        let prevSurface = prevWindowID != 0 ? (Host.shared.windows[prevWindowID] as? SurfaceWindow) : nil
        let needsChromeMount = force || !mounted || swipeBackHost.superview !== chromeHost || dockView.superview !== chromeHost
        if needsChromeMount {
            if swipeBackHost.superview !== chromeHost {
                swipeBackHost.removeFromSuperview()
                swipeBackHost.frame = chromeHost.bounds
                swipeBackHost.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeHost.addSubview(swipeBackHost)
            }
            surfacesOverlay.scrollTarget = mainSurface
            swipeBackHost.configure(
                mainSurface: mainSurface,
                prevSurface: prevSurface,
                frontSurfaces: surfacesOverlay,
                frontLibrary: libraryOverlay,
                frontTopBar: topBarView,
                previewSurfaces: previewSurfacesOverlay,
                previewLibrary: previewLibraryOverlay,
                previewTopBar: previewTopBarView
            )
            if dockView.superview !== chromeHost {
                dockView.removeFromSuperview()
                dockView.frame = chromeHost.bounds
                dockView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeHost.addSubview(dockView)
            }
            if settingsDrawer.superview !== chromeHost {
                settingsDrawer.removeFromSuperview()
                settingsDrawer.frame = chromeHost.bounds
                settingsDrawer.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                chromeHost.addSubview(settingsDrawer)
                settingsDrawer.installEdgeGesture(on: chromeHost)
            }
            chromeHost.bringSubviewToFront(swipeBackHost)
            chromeHost.bringSubviewToFront(dockView)
            chromeHost.bringSubviewToFront(settingsDrawer)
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
        previewTopBarView.refreshForAccessibility()
        topBarView.refreshForAccessibility()
        previewLibraryOverlay.refreshForAccessibility()
        libraryOverlay.refreshForAccessibility()
        previewSurfacesOverlay.refreshForAccessibility()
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

        let top = parseTopBar(args["topBar"] as? [String: Any] ?? [:])
        let previewTop = parseTopBar(args["previewTopBar"] as? [String: Any] ?? [:])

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
        pl.coverBleed = plDict["coverBleed"] as? Bool ?? false
        pl.coverVisible = plDict["coverVisible"] as? Bool ?? false
        pl.likeRect = parseRect(plDict["likeRect"])
        pl.moreRect = parseRect(plDict["moreRect"])
        pl.actionsRect = parseRect(plDict["actionsRect"])
        pl.scrubberTopY = CGFloat((plDict["scrubberTopY"] as? NSNumber)?.doubleValue ?? 0)
        pl.moreMenu = NativeMenuSpec.parse(plDict["moreMenu"])

        let lib = parseLibrary(args["library"] as? [String: Any] ?? [:])
        let previewLib = parseLibrary(args["previewLibrary"] as? [String: Any] ?? [:])

        let surf = parseSurfaces(args["surfaces"] as? [String: Any] ?? [:])
        let previewSurf = parseSurfaces(args["previewSurfaces"] as? [String: Any] ?? [:])

        let swipeDict = args["swipeBack"] as? [String: Any] ?? [:]
        var swipe = PhoneSwipeBackHost.State()
        swipe.enabled = swipeDict["enabled"] as? Bool ?? false
        swipe.routeKey = swipeDict["routeKey"] as? String ?? ""
        swipe.previewKey = swipeDict["previewKey"] as? String ?? ""
        swipe.depth = (swipeDict["depth"] as? NSNumber)?.intValue ?? 0
        swipe.dark = swipeDict["dark"] as? Bool ?? false
        swipe.reduceMotion = swipeDict["reduceMotion"] as? Bool ?? false

        let drawerState = parseSettingsDrawer(args["settingsDrawer"] as? [String: Any] ?? [:])

        // Dispatch per-section diffs so unrelated state updates never poke untouched glass views.
        let trackChanged = lastTrack != track
        let freezeFront = swipeBackHost.isFreezeFrontOverlays
        let freezePreview = swipeBackHost.isFreezePreviewOverlays
        let awaitingHandoff = swipeBackHost.isAwaitingHandoff
        let handoffFromPreview = awaitingHandoff || ((lastPreviewTopBar?.visible ?? false) && !previewTop.visible)
        if lib.visible && !dock.sorting {
            dock.inline = libraryDockInline && track.hasTrack
        }
        if trackChanged || lastDock != dock {
            dockView.apply(dock: dock, track: track)
        }
        // Freeze preview overlays during drag, settle, and commit handoff so they never
        // re-layout or blink out while previewContainer is moving or covering the screen.
        if freezePreview {
            pendingPreviewTopBar = previewTop
            pendingPreviewLibrary = previewLib
            pendingPreviewSurfaces = previewSurf
        } else {
            pendingPreviewTopBar = nil
            pendingPreviewLibrary = nil
            pendingPreviewSurfaces = nil
            if lastPreviewTopBar != previewTop {
                previewTopBarView.apply(previewTop)
            }
            if lastPreviewLibrary != previewLib {
                previewLibraryOverlay.apply(previewLib, immediate: true)
                if previewLib.visible {
                    previewLibraryOverlay.syncScrollOffset(from: libraryOverlay)
                    let alpha = max(0, min(1, (libraryOverlay.currentScrollOffsetY() - 120) / 48))
                    previewTopBarView.setCollapsedTitleAlpha(alpha)
                }
            }
            if lastPreviewSurfaces != previewSurf {
                previewSurfacesOverlay.apply(previewSurf)
            }
            lastPreviewTopBar = previewTop
            lastPreviewLibrary = previewLib
            lastPreviewSurfaces = previewSurf
        }
        // Freeze front overlays while frontContainer is being dragged or animated so
        // stray Go scroll/playback ticks never shift glass controls relative to Metal.
        if freezeFront {
            pendingFrontTopBar = top
            pendingFrontLibrary = lib
            pendingFrontSurfaces = surf
        } else {
            pendingFrontTopBar = nil
            pendingFrontLibrary = nil
            pendingFrontSurfaces = nil
            if lastTopBar != top {
                topBarView.apply(top, immediate: handoffFromPreview)
                if lib.visible {
                    let alpha = max(0, min(1, (libraryOverlay.currentScrollOffsetY() - 120) / 48))
                    topBarView.setCollapsedTitleAlpha(alpha)
                } else {
                    topBarView.setCollapsedTitleAlpha(0)
                }
            }
            if lastLibrary != lib {
                libraryOverlay.apply(lib, immediate: handoffFromPreview)
            }
            if lastSurfaces != surf {
                surfacesOverlay.apply(surf)
            }
            lastTopBar = top
            lastLibrary = lib
            lastSurfaces = surf
        }
        if lastSwipeBack != swipe || swipeBackHost.isAwaitingHandoff {
            swipeBackHost.apply(swipe, frontIsNativeUIKit: lib.visible)
        }
        if lastSettingsDrawer != drawerState {
            settingsDrawer.apply(drawerState)
            lastSettingsDrawer = drawerState
        }
        if trackChanged || lastPlayer != pl {
            transitionHost.apply(player: pl, track: track)
        }
        lastTrack = track
        lastDock = dock
        lastPlayer = pl
        lastSwipeBack = swipe
    }

    private func handleNativeLibraryScroll(offsetY: CGFloat, maxY: CGFloat) {
        let titleAlpha = max(0, min(1, (offsetY - 120) / 48))
        topBarView.setCollapsedTitleAlpha(titleAlpha)

        let dy = offsetY - libraryLastScrollY
        libraryLastScrollY = offsetY
        if (dy > 0 && libraryScrollAccum < 0) || (dy < 0 && libraryScrollAccum > 0) {
            libraryScrollAccum = 0
        }
        libraryScrollAccum += dy

        var nextInline = libraryDockInline
        if maxY < 100 || offsetY <= 24 {
            nextInline = false
        } else if !libraryDockInline && offsetY > 76 && libraryScrollAccum > 24 {
            nextInline = true
            libraryScrollAccum = 0
        } else if libraryDockInline && libraryScrollAccum < -24 {
            nextInline = false
            libraryScrollAccum = 0
        }

        if nextInline != libraryDockInline {
            libraryDockInline = nextInline
            if var d = lastDock, lastTrack?.hasTrack == true, !d.sorting {
                d.inline = nextInline
                lastDock = d
                dockView.apply(dock: d, track: lastTrack ?? dockView.track)
            }
            Self.emit(["type": "dockInline", "inline": nextInline])
        }
    }

    private func flushPendingFrontOverlays(immediate: Bool) {
        if let ft = pendingFrontTopBar {
            pendingFrontTopBar = nil
            if lastTopBar != ft {
                topBarView.apply(ft, immediate: immediate)
                lastTopBar = ft
            }
        }
        if let fl = pendingFrontLibrary {
            pendingFrontLibrary = nil
            if lastLibrary != fl {
                libraryOverlay.apply(fl)
                lastLibrary = fl
            }
        }
        if let fs = pendingFrontSurfaces {
            pendingFrontSurfaces = nil
            if lastSurfaces != fs {
                surfacesOverlay.apply(fs)
                lastSurfaces = fs
            }
        }
    }

    private func flushPendingPreviewOverlays() {
        if let pt = pendingPreviewTopBar {
            pendingPreviewTopBar = nil
            if lastPreviewTopBar != pt {
                previewTopBarView.apply(pt)
                lastPreviewTopBar = pt
            }
        }
        if let pl = pendingPreviewLibrary {
            pendingPreviewLibrary = nil
            if lastPreviewLibrary != pl {
                previewLibraryOverlay.apply(pl)
                lastPreviewLibrary = pl
            }
        }
        if let ps = pendingPreviewSurfaces {
            pendingPreviewSurfaces = nil
            if lastPreviewSurfaces != ps {
                previewSurfacesOverlay.apply(ps)
                lastPreviewSurfaces = ps
            }
        }
    }

    private func parseLibrary(_ libDict: [String: Any]) -> PhoneGlassLibraryOverlayView.State {
        var lib = PhoneGlassLibraryOverlayView.State()
        lib.visible = libDict["visible"] as? Bool ?? false
        lib.signedIn = libDict["signedIn"] as? Bool ?? false
        lib.userId = (libDict["userId"] as? NSNumber)?.int64Value ?? 0
        lib.nickname = libDict["nickname"] as? String ?? ""
        lib.avatarURL = libDict["avatarUrl"] as? String ?? ""
        lib.level = (libDict["level"] as? NSNumber)?.intValue ?? 0
        lib.follows = (libDict["follows"] as? NSNumber)?.intValue ?? 0
        lib.followers = (libDict["followers"] as? NSNumber)?.intValue ?? 0
        lib.listenSongs = (libDict["listenSongs"] as? NSNumber)?.intValue ?? 0
        lib.likedId = (libDict["likedId"] as? NSNumber)?.int64Value ?? 0
        lib.likedCoverURL = libDict["likedCoverUrl"] as? String ?? ""
        lib.likedCount = (libDict["likedCount"] as? NSNumber)?.intValue ?? 0
        lib.heartModeActive = libDict["heartModeActive"] as? Bool ?? false
        lib.tabsSelected = (libDict["tabsSelected"] as? NSNumber)?.intValue ?? 0
        lib.createdCount = (libDict["createdCount"] as? NSNumber)?.intValue ?? 0
        lib.savedCount = (libDict["savedCount"] as? NSNumber)?.intValue ?? 0
        lib.albumsCount = (libDict["albumsCount"] as? NSNumber)?.intValue ?? 0
        lib.albumsLoading = libDict["albumsLoading"] as? Bool ?? false
        if let rawCreated = libDict["created"] as? [[String: Any]] {
            lib.created = rawCreated.map { parseLibraryPlaylist($0) }
        }
        if let rawSaved = libDict["saved"] as? [[String: Any]] {
            lib.saved = rawSaved.map { parseLibraryPlaylist($0) }
        }
        if let rawAlbums = libDict["albums"] as? [[String: Any]] {
            lib.albums = rawAlbums.map { d in
                PhoneGlassLibraryOverlayView.AlbumItem(
                    id: (d["id"] as? NSNumber)?.int64Value ?? 0,
                    name: d["name"] as? String ?? "",
                    artist: d["artist"] as? String ?? "",
                    coverURL: d["coverUrl"] as? String ?? "",
                    trackCount: (d["trackCount"] as? NSNumber)?.intValue ?? 0,
                    year: d["year"] as? String ?? ""
                )
            }
        }
        lib.bottomInset = CGFloat((libDict["bottomInset"] as? NSNumber)?.doubleValue ?? 148)
        lib.clipRight = CGFloat((libDict["clipRight"] as? NSNumber)?.doubleValue ?? 0)
        lib.dark = libDict["dark"] as? Bool ?? false
        lib.accentHex = libDict["accentHex"] as? String ?? "#ec4b4d"
        lib.reduceMotion = libDict["reduceMotion"] as? Bool ?? false
        lib.reduceTransparency = libDict["reduceTransparency"] as? Bool ?? false
        lib.highContrast = libDict["highContrast"] as? Bool ?? false
        return lib
    }

    private func parseLibraryPlaylist(_ d: [String: Any]) -> PhoneGlassLibraryOverlayView.PlaylistItem {
        PhoneGlassLibraryOverlayView.PlaylistItem(
            id: (d["id"] as? NSNumber)?.int64Value ?? 0,
            name: d["name"] as? String ?? "",
            coverURL: d["coverUrl"] as? String ?? "",
            trackCount: (d["trackCount"] as? NSNumber)?.intValue ?? 0,
            creator: d["creator"] as? String ?? "",
            saved: d["saved"] as? Bool ?? false
        )
    }

    private func parseSettingsDrawer(_ d: [String: Any]) -> PhoneSettingsDrawerView.State {
        var s = PhoneSettingsDrawerView.State()
        s.enabled = d["enabled"] as? Bool ?? false
        s.signedIn = d["signedIn"] as? Bool ?? false
        s.nickname = d["nickname"] as? String ?? ""
        s.avatarURL = d["avatarUrl"] as? String ?? ""
        s.level = (d["level"] as? NSNumber)?.intValue ?? 0
        s.listenSongs = (d["listenSongs"] as? NSNumber)?.intValue ?? 0
        s.inboxUnread = (d["inboxUnread"] as? NSNumber)?.intValue ?? 0
        s.playerStyle = d["playerStyle"] as? String ?? ""
        s.playerStyleLabel = d["playerStyleLabel"] as? String ?? "专辑封面"
        s.transitionMode = d["transitionMode"] as? String ?? "automix"
        s.transitionLabel = d["transitionLabel"] as? String ?? "自动混音（AutoMix）"
        s.quality = d["quality"] as? String ?? "exhigh"
        s.qualityLabel = d["qualityLabel"] as? String ?? "极高"
        s.interludeComments = d["interludeComments"] as? Bool ?? false
        s.cacheLimitMB = (d["cacheLimitMb"] as? NSNumber)?.intValue ?? 1024
        s.cacheLimitLabel = d["cacheLimitLabel"] as? String ?? "1 GB"
        s.cacheUsage = d["cacheUsage"] as? String ?? ""
        s.appearance = d["appearance"] as? String ?? ""
        s.appearanceLabel = d["appearanceLabel"] as? String ?? "跟随系统"
        s.dark = d["dark"] as? Bool ?? false
        s.accentHex = d["accentHex"] as? String ?? "#ec4b4d"
        s.reduceMotion = d["reduceMotion"] as? Bool ?? false
        s.reduceTransparency = d["reduceTransparency"] as? Bool ?? false
        s.highContrast = d["highContrast"] as? Bool ?? false
        return s
    }

    private func parseTopBar(_ topDict: [String: Any]) -> PhoneGlassTopBarView.State {
        var top = PhoneGlassTopBarView.State()
        top.visible = topDict["visible"] as? Bool ?? false
        top.onDark = topDict["onDark"] as? Bool ?? false
        top.sorting = topDict["sorting"] as? Bool ?? false
        top.sortSending = topDict["sortSending"] as? Bool ?? false
        top.backTitle = topDict["backTitle"] as? String ?? ""
        top.leftKind = topDict["leftKind"] as? String ?? ""
        top.title = topDict["title"] as? String ?? ""
        top.rightKind = topDict["rightKind"] as? String ?? ""
        top.rightDisabled = topDict["rightDisabled"] as? Bool ?? false
        top.rightLabel = topDict["rightLabel"] as? String ?? ""
        top.swipeProgress = CGFloat((topDict["swipeProgress"] as? NSNumber)?.doubleValue ?? 0)
        top.offsetX = CGFloat((topDict["offsetX"] as? NSNumber)?.doubleValue ?? 0)
        top.clipRight = CGFloat((topDict["clipRight"] as? NSNumber)?.doubleValue ?? 0)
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
        return top
    }

    private func parseSurfaces(_ surfDict: [String: Any]) -> PhoneGlassSurfacesOverlayView.State {
        var surf = PhoneGlassSurfacesOverlayView.State()
        surf.visible = surfDict["visible"] as? Bool ?? false
        surf.clipRight = CGFloat((surfDict["clipRight"] as? NSNumber)?.doubleValue ?? 0)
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
        return surf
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
