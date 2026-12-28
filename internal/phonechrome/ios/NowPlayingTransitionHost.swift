import UIKit
import QuartzCore

/// Native 120Hz Apple Music iOS 26.3 Now Playing expand/collapse transition host:
///   - Live presentation capture on every interruption/reversal: cancelling an
///     incomplete pull-up or reversing mid-open animates from the EXACT live
///     on-screen frame & corner radius — never jumping to the full cover rect.
///   - Live cover stays 100% visible during downward sheet drag (no vanishing).
///   - Seamless mini-player handoff: native UIGlassEffect capsule + title +
///     controls fade in smoothly during the collapse while hiding ONLY the
///     artwork slot until the flying square artwork locks home in the same
///     transaction (zero "cover-only" flash frame).
///   - Vibrant artwork-synced transition backdrop matching Go's drawLivingBackdrop
///     palette and MediaCoreUI LiveColorAdjustmentsLayer stops.
///   - Full Portrait & Landscape Apple Music geometry + gesture gating.
final class NowPlayingTransitionHost: PassthroughView, UIGestureRecognizerDelegate {
    struct PlayerModel: Equatable {
        var expanded = false
        var lyricsOpen = false
        var modalOpen = false
        var wide = false
        var retroStyle = false
        var canLike = true
        var liked = false
        var hasLyrics = true
        var isPodcast = false
        var hasComments = true
        var commentCount = ""
        var queueOpen = false
        var accentHex = "#e03131"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
        var coverRect = CGRect.zero
        var coverThumb = false
        var coverBleed = false
        var coverVisible = false
        var likeRect = CGRect.zero
        var moreRect = CGRect.zero
        var actionsRect = CGRect.zero
        var scrubberTopY: CGFloat = 0
        var moreMenu: NativeMenuSpec?
    }

    var onTransitionPhase: ((String, CGFloat) -> Void)?
    var onDismissed: (() -> Void)?

    private weak var underlayView: UIView?
    private weak var dockView: PhoneGlassDockView?
    private weak var npSurface: SurfaceWindow?

    private let underlayDimView = UIView()
    private let sheetClipView = UIView()

    // Artwork-synced vibrant transition backdrop (UIView-backed gradient layers
    // animate smoothly with UIViewPropertyAnimator springs without snapping).
    private let sheetPaletteView = ChromeGradientView()
    private let sheetBackdropImage = UIImageView()
    private let sheetBackdropBlur = UIVisualEffectView(effect: UIBlurEffect(style: .systemUltraThinMaterialDark))
    private let sheetVibrancyView = ChromeGradientView()

    private let npHolderView = UIView()
    let glassOverlay = NowPlayingGlassOverlayView()

    // Window-space shared artwork flight view (strictly 1:1 square aspect ratio).
    // flightShadowCaster sits inset behind flightCoverImage so its drop shadow
    // matches Go's Shadow(0, 20, 42, -12, rgba(0,0,0,0.52)) with zero side/top halo.
    private let flightCoverShadow = UIView()
    private let flightShadowCaster = UIView()
    private let flightCoverImage = UIImageView()

    private var player = PlayerModel()
    private var track = PhoneGlassDockView.TrackModel()
    private var isOpen = false
    private var isTransitioning = false
    private var isClosing = false
    private var isInteractiveOpening = false
    private var activeAnimator: UIViewPropertyAnimator?
    private var contentFadeAnimator: UIViewPropertyAnimator?
    private var glassRevealAnimator: UIViewPropertyAnimator?
    private var openHandoffWorkItem: DispatchWorkItem?
    private var awaitingOpenHandoff = false
    private var openTargetCoverRect: CGRect = .zero
    private var dismissPan: UIPanGestureRecognizer!
    private var panStartLocation: CGPoint = .zero
    private var isDraggingDismiss = false
    private var isBouncingBack = false
    private var currentDragY: CGFloat = 0
    private var savedBarStyle: String?

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear

        underlayDimView.backgroundColor = .black
        underlayDimView.alpha = 0
        underlayDimView.isUserInteractionEnabled = false
        addSubview(underlayDimView)

        sheetClipView.clipsToBounds = true
        sheetClipView.layer.cornerCurve = .continuous
        sheetClipView.backgroundColor = UIColor(red: 0.09, green: 0.09, blue: 0.11, alpha: 1.0)
        sheetClipView.isHidden = true
        addSubview(sheetClipView)

        // Palette wash behind blurred artwork
        sheetPaletteView.gradientLayer.startPoint = CGPoint(x: 0.5, y: 0.0)
        sheetPaletteView.gradientLayer.endPoint = CGPoint(x: 0.5, y: 1.0)
        sheetPaletteView.gradientLayer.colors = [
            UIColor(hexString: "#24242c").cgColor,
            UIColor(hexString: "#141418").cgColor,
        ]
        sheetPaletteView.isUserInteractionEnabled = false
        sheetClipView.addSubview(sheetPaletteView)

        // Saturated oversized artwork image softened by ultra-thin dark material
        sheetBackdropImage.contentMode = .scaleAspectFill
        sheetBackdropImage.clipsToBounds = true
        sheetBackdropImage.alpha = 0.85
        sheetClipView.addSubview(sheetBackdropImage)

        sheetClipView.addSubview(sheetBackdropBlur)

        // Exact MediaCoreUI LiveColorAdjustmentsLayer stops (matching backdrop_living.go drawVibrancy)
        sheetVibrancyView.gradientLayer.startPoint = CGPoint(x: 0.5, y: 0.0)
        sheetVibrancyView.gradientLayer.endPoint = CGPoint(x: 0.5, y: 1.0)
        sheetVibrancyView.gradientLayer.colors = [
            UIColor(white: 0, alpha: 0.54).cgColor,
            UIColor(white: 0, alpha: 0.10).cgColor,
            UIColor(white: 0, alpha: 0.00).cgColor,
            UIColor(white: 0, alpha: 0.10).cgColor,
            UIColor(white: 0, alpha: 0.30).cgColor,
            UIColor(white: 0, alpha: 0.44).cgColor,
        ]
        sheetVibrancyView.gradientLayer.locations = [0.0, 0.14, 0.22, 0.58, 0.84, 1.0]
        sheetVibrancyView.isUserInteractionEnabled = false
        sheetClipView.addSubview(sheetVibrancyView)

        // Live Go Metal Now Playing SurfaceView holder (always 1:1 full screen, NEVER squished)
        npHolderView.backgroundColor = .clear
        sheetClipView.addSubview(npHolderView)

        // Native iOS 26 .clear Liquid Glass overlay riding locked inside sheetClipView
        glassOverlay.alpha = 0
        sheetClipView.addSubview(glassOverlay)

        // Window-coordinate flying album artwork
        flightCoverShadow.backgroundColor = .clear
        flightCoverShadow.isUserInteractionEnabled = false
        flightCoverShadow.isHidden = true
        addSubview(flightCoverShadow)

        flightShadowCaster.backgroundColor = .black
        flightShadowCaster.isUserInteractionEnabled = false
        flightShadowCaster.layer.cornerCurve = .continuous
        flightShadowCaster.layer.shadowColor = UIColor.black.cgColor
        flightShadowCaster.layer.shadowOffset = CGSize(width: 0, height: 18)
        flightShadowCaster.layer.shadowRadius = 17
        flightShadowCaster.layer.shadowOpacity = 1
        flightShadowCaster.alpha = 0
        flightCoverShadow.addSubview(flightShadowCaster)

        flightCoverImage.contentMode = .scaleAspectFill
        flightCoverImage.clipsToBounds = true
        flightCoverImage.layer.cornerCurve = .continuous
        flightCoverImage.backgroundColor = UIColor(white: 1, alpha: 0.10)
        flightCoverShadow.addSubview(flightCoverImage)

        dismissPan = UIPanGestureRecognizer(target: self, action: #selector(handleDismissPan(_:)))
        dismissPan.delegate = self
        dismissPan.cancelsTouchesInView = true
        sheetClipView.addGestureRecognizer(dismissPan)

        let midFlightTap = UITapGestureRecognizer(target: self, action: #selector(handleMidFlightTap))
        midFlightTap.delegate = self
        sheetClipView.addGestureRecognizer(midFlightTap)
    }

    required init?(coder: NSCoder) { fatalError() }

    func configure(underlay: UIView, dock: PhoneGlassDockView, npSurface: SurfaceWindow?) {
        self.underlayView = underlay
        self.dockView = dock
        if let npSurface, self.npSurface !== npSurface {
            self.npSurface = npSurface
            if npHolderView.bounds.width <= 0 || npHolderView.bounds.height <= 0 {
                npHolderView.frame = bounds
            }
            npSurface.removeFromSuperview()
            npSurface.frame = npHolderView.bounds
            npSurface.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            npHolderView.addSubview(npSurface)
            if npSurface.bounds.width > 0 && npSurface.bounds.height > 0 {
                npSurface.reportSize()
            }
        }
    }

    func updateArtwork(trackId: Int64, image: UIImage?) {
        guard track.trackId == trackId else { return }
        flightCoverImage.image = image
        flightCoverImage.backgroundColor = image != nil ? .clear : UIColor(white: 1, alpha: 0.08)
        sheetBackdropImage.image = image
    }

    func refreshForAccessibility() {
        glassOverlay.refreshForAccessibility()
    }

    func apply(player nextPlayer: PlayerModel, track nextTrack: PhoneGlassDockView.TrackModel) {
        let oldCover = player.coverRect
        let wasExpanded = player.expanded
        player = nextPlayer
        track = nextTrack
        let topCol = UIColor(hexString: nextTrack.backdropTopHex, fallback: UIColor(red: 0.14, green: 0.14, blue: 0.17, alpha: 1))
        let botCol = UIColor(hexString: nextTrack.backdropBotHex, fallback: UIColor(red: 0.08, green: 0.08, blue: 0.10, alpha: 1))
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        sheetPaletteView.gradientLayer.colors = [topCol.cgColor, botCol.cgColor]
        flightShadowCaster.layer.shadowColor = resolvedCoverShadowColor(from: botCol).cgColor
        CATransaction.commit()
        syncFlightVisuals()
        glassOverlay.apply(nextPlayer)

        // If Go closed Now Playing programmatically (e.g., navigating to an
        // artist, album, or podcast page), dismiss the transition host so the
        // user is never stranded on a blank #141416 surface.
        if wasExpanded && !nextPlayer.expanded && isOpen && !isClosing && !isTransitioning && !isInteractiveOpening {
            close(animated: true)
            return
        }

        // Deterministic open handoff: as soon as Go reports it has rendered the
        // live cover into the Metal surface, wait ~2 vsyncs so Metal has 100%
        // presented the opaque cover underneath, then hide flightCoverShadow.
        // Because flightCoverShadow carries shadowOpacity == 0 during open,
        // hiding it changes literally 0 pixels on screen (zero flash!).
        if awaitingOpenHandoff && nextPlayer.coverVisible && isOpen && !isClosing && !isTransitioning {
            awaitingOpenHandoff = false
            openHandoffWorkItem?.cancel()
            let work = DispatchWorkItem { [weak self] in
                guard let self, self.isOpen, !self.isClosing, !self.isTransitioning else { return }
                CATransaction.begin()
                CATransaction.setDisableActions(true)
                self.flightCoverShadow.isHidden = true
                CATransaction.commit()
            }
            openHandoffWorkItem = work
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.032, execute: work)
        }

        // If Go's real coverRect arrives (or shifts) while the open flight is
        // still running, seamlessly align the landing rect to eliminate any jump.
        if isOpen && isTransitioning && !isClosing && !isInteractiveOpening && nextPlayer.coverRect.width > 20 && nextPlayer.coverRect != oldCover {
            let exactArt = resolvedFullCoverRect()
            let dx = abs(exactArt.minX - openTargetCoverRect.minX)
            let dy = abs(exactArt.minY - openTargetCoverRect.minY)
            let dw = abs(exactArt.width - openTargetCoverRect.width)
            if dx > 1.5 || dy > 1.5 || dw > 1.5 {
                openTargetCoverRect = exactArt
                let corner = resolvedFullCoverCorner(for: exactArt)
                let shadow = resolvedFullCoverShadowOpacity()
                UIView.animate(withDuration: 0.12, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
                    self.applyFlightCover(rect: exactArt, cornerRadius: corner, shadowOpacity: shadow)
                }
            }
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        underlayDimView.frame = bounds
        if isOpen && !isTransitioning && !isDraggingDismiss {
            sheetClipView.frame = bounds
            syncBackdropFrames()
            npHolderView.transform = .identity
            npHolderView.frame = bounds
            glassOverlay.frame = bounds
            npSurface?.reportSize()
        } else if !isOpen && !isTransitioning && !isDraggingDismiss {
            npHolderView.transform = .identity
            npHolderView.frame = bounds
            glassOverlay.frame = bounds
        }
    }

    private func syncBackdropFrames() {
        let b = sheetClipView.bounds
        sheetPaletteView.frame = b
        sheetVibrancyView.frame = b
        // Slightly oversized artwork so edges remain richly colored while morphing.
        sheetBackdropImage.frame = b.insetBy(dx: -b.width * 0.12, dy: -b.height * 0.12)
        sheetBackdropBlur.frame = b
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !sheetClipView.isHidden, sheetClipView.alpha > 0.01 else { return nil }
        let local = convert(point, to: sheetClipView)
        if sheetClipView.bounds.contains(local) {
            return sheetClipView.hitTest(local, with: event) ?? sheetClipView
        }
        return nil
    }

    // MARK: - Status Bar Light Content

    private func setLightStatusBar(_ light: Bool) {
        if light {
            if savedBarStyle == nil {
                savedBarStyle = Host.shared.root.barStyle
            }
            guard Host.shared.root.barStyle != "light" else { return }
            Host.shared.root.barStyle = "light"
            Host.shared.root.setNeedsStatusBarAppearanceUpdate()
        } else {
            let restore = savedBarStyle ?? "auto"
            savedBarStyle = nil
            guard Host.shared.root.barStyle != restore else { return }
            Host.shared.root.barStyle = restore
            Host.shared.root.setNeedsStatusBarAppearanceUpdate()
        }
    }

    // MARK: - Gesture Gating

    func gestureRecognizer(_ gr: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        if gr === dismissPan {
            if touch.view is UIControl { return false }
            panStartLocation = touch.location(in: sheetClipView)
            return isOpen && !player.modalOpen && (!isTransitioning || isBouncingBack)
        }
        return isClosing && isTransitioning
    }

    override func gestureRecognizerShouldBegin(_ gr: UIGestureRecognizer) -> Bool {
        guard gr === dismissPan else { return isClosing && isTransitioning }
        guard isOpen, !player.modalOpen, (!isTransitioning || isBouncingBack) else { return false }
        let v = dismissPan.velocity(in: sheetClipView)
        guard v.y > 0, abs(v.y) > abs(v.x) * 1.15 else { return false }

        let safeTop = window?.safeAreaInsets.top ?? safeAreaInsets.top
        let isLandscape = bounds.width > bounds.height
        if isLandscape {
            // In landscape two-column mode, top grabber OR left artwork column above scrubber drags down;
            // right column stays 100% dedicated to scrolling lyrics/queue/comments.
            if panStartLocation.y <= safeTop + 36 { return true }
            if panStartLocation.x <= bounds.width * 0.48 {
                let maxY = player.scrubberTopY > 40 ? player.scrubberTopY - 8 : bounds.height * 0.62
                return panStartLocation.y <= maxY
            }
            return false
        }

        if player.lyricsOpen {
            return panStartLocation.y <= safeTop + 124
        }
        let maxY: CGFloat
        if player.scrubberTopY > 80 {
            maxY = player.scrubberTopY - 8
        } else {
            let safeBottom = window?.safeAreaInsets.bottom ?? safeAreaInsets.bottom
            maxY = max(safeTop + 140, bounds.height - safeBottom - 260)
        }
        return panStartLocation.y <= maxY
    }

    @objc private func handleMidFlightTap() {
        guard isClosing && isTransitioning else { return }
        open(animated: true)
    }

    // MARK: - Live Presentation Capture (Zero-Jump Mid-Flight Interruption)

    private struct LiveSnapshot {
        let hadActiveFlight: Bool
        let sheetFrame: CGRect
        let sheetRadius: CGFloat
        let sheetAlpha: CGFloat
        let coverFrame: CGRect
        let coverRadius: CGFloat
        let coverShadow: Float
        let npAlpha: CGFloat
        let underlayTransform: CGAffineTransform
        let underlayRadius: CGFloat
        let dimAlpha: CGFloat
    }

    private func captureLivePresentation() -> LiveSnapshot {
        let sheetPres = sheetClipView.layer.presentation()
        let coverPres = flightCoverShadow.layer.presentation()
        let imgPres = flightCoverImage.layer.presentation()
        let npPres = npHolderView.layer.presentation()
        let underPres = underlayView?.layer.presentation()
        let dimPres = underlayDimView.layer.presentation()

        let hasFlight = !flightCoverShadow.isHidden
        let sFrame = sheetPres?.frame ?? sheetClipView.frame
        let sRad = sheetPres?.cornerRadius ?? sheetClipView.layer.cornerRadius
        let sAlpha = CGFloat(sheetPres?.opacity ?? Float(sheetClipView.alpha))

        let fullArt = resolvedFullCoverRect().offsetBy(dx: 0, dy: currentDragY)
        let fullCorner = resolvedFullCoverCorner(for: fullArt)
        let cFrame = hasFlight ? (coverPres?.frame ?? flightCoverShadow.frame) : fullArt
        let cRad = hasFlight ? (imgPres?.cornerRadius ?? flightCoverImage.layer.cornerRadius) : fullCorner
        let cShadow: Float = hasFlight
            ? (flightShadowCaster.layer.presentation()?.opacity ?? Float(flightShadowCaster.alpha))
            : resolvedFullCoverShadowOpacity()
        let npA = CGFloat(npPres?.opacity ?? Float(npHolderView.alpha))
        let uTx = underPres?.affineTransform() ?? underlayView?.transform ?? .identity
        let uRad = underPres?.cornerRadius ?? underlayView?.layer.cornerRadius ?? 0
        let dA = CGFloat(dimPres?.opacity ?? Float(underlayDimView.alpha))

        return LiveSnapshot(
            hadActiveFlight: hasFlight,
            sheetFrame: sFrame,
            sheetRadius: sRad,
            sheetAlpha: sAlpha,
            coverFrame: cFrame,
            coverRadius: cRad,
            coverShadow: cShadow,
            npAlpha: npA,
            underlayTransform: uTx,
            underlayRadius: uRad,
            dimAlpha: dA
        )
    }

    private func freezeFromSnapshot(_ snap: LiveSnapshot) {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        sheetClipView.frame = snap.sheetFrame
        sheetClipView.layer.cornerRadius = snap.sheetRadius
        sheetClipView.alpha = max(0.01, snap.sheetAlpha)
        syncBackdropFrames()
        npHolderView.transform = .identity
        npHolderView.frame = bounds
        npHolderView.alpha = snap.npAlpha
        glassOverlay.frame = bounds
        glassOverlay.alpha = snap.npAlpha
        applyFlightCover(rect: snap.coverFrame, cornerRadius: snap.coverRadius, shadowOpacity: snap.coverShadow)
        underlayView?.transform = snap.underlayTransform
        underlayView?.layer.cornerRadius = snap.underlayRadius
        underlayDimView.alpha = snap.dimAlpha
        CATransaction.commit()
    }

    // MARK: - Open (Mini Capsule → Edge-to-Edge Apple Music Sheet)

    func open(animated: Bool) {
        let wasVisible = !sheetClipView.isHidden && (isOpen || isTransitioning || isClosing)
        let snap = wasVisible ? captureLivePresentation() : nil

        cancelRunningAnimation()
        isOpen = true
        isClosing = false
        isInteractiveOpening = false
        currentDragY = 0
        isTransitioning = animated && !player.reduceMotion

        let miniFrame = resolvedMiniFrame()
        let miniArt = resolvedMiniArtFrame(miniFrame: miniFrame)
        let fullArt = resolvedFullCoverRect()
        openTargetCoverRect = fullArt
        let displayRad = LiquidGlassFactory.displayCornerRadius(for: window)
        let fullCorner = resolvedFullCoverCorner(for: fullArt)

        syncFlightVisuals()
        setLightStatusBar(true)
        sheetClipView.isHidden = false
        sheetClipView.isUserInteractionEnabled = true
        npSurface?.requestFrame()

        if !animated || player.reduceMotion {
            applyExpandedRestingState()
            dockView?.setMiniPlayerHiddenForFlight(true)
            onTransitionPhase?("open", 1)
            return
        }

        if let snap {
            // Seamlessly reverse from exact mid-flight presentation!
            freezeFromSnapshot(snap)
        } else {
            sheetClipView.frame = miniFrame
            sheetClipView.layer.cornerRadius = miniFrame.height * 0.5
            sheetClipView.alpha = 1
            syncBackdropFrames()
            npHolderView.transform = .identity
            npHolderView.frame = bounds
            npHolderView.alpha = 0
            glassOverlay.frame = bounds
            glassOverlay.alpha = 0
            applyFlightCover(rect: miniArt, cornerRadius: dockView?.dock.inline == true ? 7 : 8, shadowOpacity: 0)
        }

        flightCoverShadow.isHidden = player.retroStyle
        flightCoverShadow.alpha = 1
        sheetClipView.accessibilityViewIsModal = true
        dockView?.setMiniPlayerHiddenForFlight(true)
        onTransitionPhase?("opening", 0)

        let fullShadow = resolvedFullCoverShadowOpacity()
        let timing = UISpringTimingParameters(duration: 0.325, bounce: 0.20)
        let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
        anim.addAnimations {
            self.applyUnderlayProgress(1)
            self.sheetClipView.frame = self.bounds
            self.sheetClipView.layer.cornerRadius = displayRad
            self.sheetClipView.alpha = 1
            self.syncBackdropFrames()
            self.applyFlightCover(rect: fullArt, cornerRadius: fullCorner, shadowOpacity: fullShadow)
        }
        anim.addCompletion { [weak self] pos in
            guard let self, pos == .end, !self.isClosing else { return }
            self.finishOpenWithAtomicHandoff()
        }

        let fadeAnim = UIViewPropertyAnimator(duration: 0.18, curve: .easeOut) {
            self.npHolderView.alpha = 1
            self.glassOverlay.alpha = 1
        }
        activeAnimator = anim
        contentFadeAnimator = fadeAnim
        anim.startAnimation()
        fadeAnim.startAnimation(afterDelay: snap != nil ? 0.0 : 0.06)
    }

    // MARK: - Close (From ANY Live State → Mini Capsule + Seamless Glass Handoff)

    func close(animated: Bool, initialVelocity: CGFloat = 0) {
        guard isOpen || isTransitioning || isInteractiveOpening else { return }
        // Capture exact live presentation BEFORE stopping running animators!
        // Guarantees cancelling a 20% pull-up or mid-open reverses from 20%,
        // NEVER jumping to the 100% expanded cover position.
        let snap = captureLivePresentation()

        cancelRunningAnimation()
        isClosing = true
        isInteractiveOpening = false
        currentDragY = 0
        isTransitioning = animated && !player.reduceMotion

        let miniFrame = resolvedMiniFrame()
        let miniArt = resolvedMiniArtFrame(miniFrame: miniFrame)
        let miniCorner: CGFloat = dockView?.dock.inline == true ? 7 : 8

        syncFlightVisuals()
        setLightStatusBar(false)

        if !animated || player.reduceMotion {
            finishClosedState(triggerCatch: false)
            return
        }

        // Freeze model layer at exact live on-screen pixels (whether 20% pulled up,
        // 40% opening, 100% open, or dragged down by 200pt!).
        // Keep shadowOpacity == 0 so flightCoverShadow never runs an off-curve CALayer shadow animation.
        freezeFromSnapshot(snap)
        flightCoverShadow.isHidden = player.retroStyle
        flightCoverShadow.alpha = 1
        onTransitionPhase?("closing", 1)

        // Rapidly fade secondary sheet controls at 1:1 scale (never squished or shifted).
        let fadeAnim = UIViewPropertyAnimator(duration: 0.085, curve: .easeIn) {
            self.npHolderView.alpha = 0
            self.glassOverlay.alpha = 0
        }
        contentFadeAnimator = fadeAnim
        fadeAnim.startAnimation()

        // Seamless mini-player handoff (ZERO cover-only flash frame & ZERO detached bounce!):
        // Hide ONLY miniArtworkView inside the native glass bar, and crossfade
        // miniGlass (glass capsule + title + play/next) in smoothly while
        // sheetClipView dissolves over it. When the tight spring lands on the exact
        // unscaled resting miniArt rect, finishClosedState swaps miniArtworkView.alpha = 1
        // and flightCoverShadow.isHidden = true in one atomic CATransaction AND triggers
        // Glass Catch so the artwork swells together with the glass bar.
        dockView?.setMiniArtworkHiddenForFlight(true)
        dockView?.setMiniGlassAlpha(0)
        let remainingRatio = max(0.15, min(1.0, abs(snap.sheetFrame.minY - miniFrame.minY) / max(1, miniFrame.minY)))
        let revealAnim = UIViewPropertyAnimator(duration: 0.15, curve: .easeOut) {
            self.dockView?.setMiniGlassAlpha(1)
            self.sheetClipView.alpha = 0
        }
        glassRevealAnimator = revealAnim
        revealAnim.startAnimation(afterDelay: 0.06 * Double(remainingRatio))

        let normV = max(0, min(6, initialVelocity / max(1, bounds.height)))
        let timing = UISpringTimingParameters(
            duration: 0.28,
            bounce: 0.06,
            initialVelocity: CGVector(dx: 0, dy: normV)
        )
        let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
        anim.addAnimations {
            self.applyUnderlayProgress(0)
            self.sheetClipView.frame = miniFrame
            self.sheetClipView.layer.cornerRadius = miniFrame.height * 0.5
            self.syncBackdropFrames()
            self.applyFlightCover(rect: miniArt, cornerRadius: miniCorner, shadowOpacity: 0)
        }
        anim.addCompletion { [weak self] pos in
            guard let self, pos == .end, self.isClosing else { return }
            self.finishClosedState(triggerCatch: true)
        }
        activeAnimator = anim
        anim.startAnimation()
    }

    // MARK: - Interactive Upward Pull from MiniPlayer

    func beginInteractiveOpen() {
        let wasVisible = !sheetClipView.isHidden && (isOpen || isTransitioning || isClosing)
        let snap = wasVisible ? captureLivePresentation() : nil

        cancelRunningAnimation()
        isOpen = true
        isClosing = false
        isInteractiveOpening = true
        currentDragY = 0
        isTransitioning = true

        let miniFrame = resolvedMiniFrame()
        let miniArt = resolvedMiniArtFrame(miniFrame: miniFrame)
        syncFlightVisuals()
        setLightStatusBar(true)

        sheetClipView.isHidden = false
        sheetClipView.isUserInteractionEnabled = false
        if let snap {
            freezeFromSnapshot(snap)
        } else {
            sheetClipView.alpha = 1
            sheetClipView.frame = miniFrame
            sheetClipView.layer.cornerRadius = miniFrame.height * 0.5
            syncBackdropFrames()

            npHolderView.transform = .identity
            npHolderView.frame = bounds
            npHolderView.alpha = 0
            glassOverlay.frame = bounds
            glassOverlay.alpha = 0

            applyFlightCover(rect: miniArt, cornerRadius: dockView?.dock.inline == true ? 7 : 8, shadowOpacity: 0)
        }
        flightCoverShadow.isHidden = player.retroStyle
        flightCoverShadow.alpha = 1
        sheetClipView.accessibilityViewIsModal = true
        dockView?.setMiniPlayerHiddenForFlight(true)
        npSurface?.requestFrame()
        onTransitionPhase?("opening", 0)
    }

    func updateInteractiveOpen(pullUp: CGFloat) {
        guard isInteractiveOpening && !isClosing else { return }
        let miniFrame = resolvedMiniFrame()
        let miniArt = resolvedMiniArtFrame(miniFrame: miniFrame)
        let fullArt = resolvedFullCoverRect()
        let travel = max(200, miniFrame.minY)
        let p = max(0, min(1, pullUp / travel))

        let displayRad = LiquidGlassFactory.displayCornerRadius(for: window)
        let box = lerpRect(miniFrame, bounds, p)
        sheetClipView.frame = box
        sheetClipView.layer.cornerRadius = lerp(miniFrame.height * 0.5, displayRad, p)
        syncBackdropFrames()

        npHolderView.transform = .identity
        npHolderView.alpha = smoothstep(0.30, 0.82, p)
        glassOverlay.alpha = npHolderView.alpha

        let fullCorner = resolvedFullCoverCorner(for: fullArt)
        let fullShadow = resolvedFullCoverShadowOpacity()
        let miniCorner: CGFloat = dockView?.dock.inline == true ? 7 : 8
        applyFlightCover(
            rect: lerpRect(miniArt, fullArt, p),
            cornerRadius: lerp(miniCorner, fullCorner, p),
            shadowOpacity: fullShadow * Float(p)
        )
        applyUnderlayProgress(p)
    }

    func endInteractiveOpen(pullUp: CGFloat, upwardVelocity: CGFloat) {
        guard isInteractiveOpening && !isClosing else { return }
        isInteractiveOpening = false
        let miniFrame = resolvedMiniFrame()
        let travel = max(200, miniFrame.minY)
        let projected = pullUp + upwardVelocity * 0.14
        let commit = pullUp >= 20 && projected >= min(120, travel * 0.25)
        sheetClipView.isUserInteractionEnabled = true
        if commit {
            finishInteractiveOpenToFull(upwardVelocity: upwardVelocity)
        } else {
            // Reverses cleanly from the EXACT partial pull-up position via captureLivePresentation()!
            close(animated: true, initialVelocity: max(0, -upwardVelocity))
        }
    }

    private func finishInteractiveOpenToFull(upwardVelocity: CGFloat) {
        let displayRad = LiquidGlassFactory.displayCornerRadius(for: window)
        let fullArt = resolvedFullCoverRect()
        openTargetCoverRect = fullArt
        let fullCorner = resolvedFullCoverCorner(for: fullArt)
        let fullShadow = resolvedFullCoverShadowOpacity()
        let normV = max(0, min(6, upwardVelocity / max(1, bounds.height)))
        let timing = UISpringTimingParameters(
            duration: 0.325,
            bounce: 0.20,
            initialVelocity: CGVector(dx: 0, dy: normV)
        )
        let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
        anim.addAnimations {
            self.applyUnderlayProgress(1)
            self.sheetClipView.frame = self.bounds
            self.sheetClipView.layer.cornerRadius = displayRad
            self.sheetClipView.alpha = 1
            self.syncBackdropFrames()
            self.npHolderView.transform = .identity
            self.npHolderView.alpha = 1
            self.glassOverlay.alpha = 1
            self.applyFlightCover(rect: fullArt, cornerRadius: fullCorner, shadowOpacity: fullShadow)
        }
        anim.addCompletion { [weak self] pos in
            guard let self, pos == .end, !self.isClosing else { return }
            self.finishOpenWithAtomicHandoff()
        }
        activeAnimator = anim
        anim.startAnimation()
    }

    // MARK: - Interactive 1:1 Downward Sheet Pull (Apple Music UISheetPresentationController)

    @objc private func handleDismissPan(_ gr: UIPanGestureRecognizer) {
        let translation = gr.translation(in: self)
        let velocity = gr.velocity(in: self)
        let pullY = max(0, translation.y)

        switch gr.state {
        case .began:
            cancelRunningAnimation()
            isBouncingBack = false
            isTransitioning = false
            isDraggingDismiss = true
            isClosing = false
            currentDragY = 0
            // Keep Go's live cover visible throughout the downward drag!
            flightCoverShadow.isHidden = true
            onTransitionPhase?("dragging", 1)
        case .changed:
            currentDragY = pullY
            let displayRad = max(36, LiquidGlassFactory.displayCornerRadius(for: window))
            let dragProgress = max(0, min(1, pullY / max(220, bounds.height * 0.45)))
            sheetClipView.frame = CGRect(x: 0, y: pullY, width: bounds.width, height: bounds.height)
            sheetClipView.layer.cornerRadius = displayRad
            syncBackdropFrames()
            npHolderView.transform = .identity
            npHolderView.frame = sheetClipView.bounds
            glassOverlay.frame = sheetClipView.bounds
            applyUnderlayProgress(1.0 - dragProgress)
        case .ended, .cancelled, .failed:
            isDraggingDismiss = false
            let travel = max(200, bounds.height - 96)
            let projected = pullY + max(0, velocity.y) * 0.14
            let commit = gr.state == .ended && pullY >= 24 && projected >= min(115, travel * 0.22)
            if commit {
                close(animated: true, initialVelocity: max(0, velocity.y))
            } else {
                currentDragY = 0
                let displayRad = LiquidGlassFactory.displayCornerRadius(for: window)
                let timing = UISpringTimingParameters(duration: 0.325, bounce: 0.16)
                let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                isTransitioning = true
                isBouncingBack = true
                anim.addAnimations {
                    self.applyUnderlayProgress(1)
                    self.sheetClipView.frame = self.bounds
                    self.sheetClipView.layer.cornerRadius = displayRad
                    self.syncBackdropFrames()
                }
                anim.addCompletion { [weak self] pos in
                    guard let self, pos == .end else { return }
                    self.isBouncingBack = false
                    self.applyExpandedRestingState()
                    self.onTransitionPhase?("open", 1)
                }
                activeAnimator = anim
                anim.startAnimation()
            }
        default:
            break
        }
    }

    // MARK: - Helpers

    private func cancelRunningAnimation() {
        openHandoffWorkItem?.cancel()
        openHandoffWorkItem = nil
        awaitingOpenHandoff = false
        if let anim = activeAnimator {
            anim.stopAnimation(true)
            activeAnimator = nil
        }
        if let fade = contentFadeAnimator {
            fade.stopAnimation(true)
            contentFadeAnimator = nil
        }
        if let rev = glassRevealAnimator {
            rev.stopAnimation(true)
            glassRevealAnimator = nil
        }
    }

    /// Completes an open animation without a 1-frame blank cover blink:
    /// tells Go to unhide its live Metal cover FIRST while keeping the
    /// pixel-aligned 800px flying cover on top for ~2 display frames, then
    /// removes the overlay once Go's cover is already presented underneath.
    private func finishOpenWithAtomicHandoff() {
        isTransitioning = false
        isClosing = false
        isInteractiveOpening = false
        isOpen = true
        currentDragY = 0
        sheetClipView.isHidden = false
        sheetClipView.alpha = 1
        sheetClipView.frame = bounds
        sheetClipView.layer.cornerRadius = 0
        syncBackdropFrames()
        npHolderView.transform = .identity
        npHolderView.frame = bounds
        npHolderView.alpha = 1
        glassOverlay.frame = bounds
        glassOverlay.alpha = 1
        applyUnderlayProgress(1)

        // Snap flightCoverShadow to the latest exact coverRect if Go already reported it,
        // then crossfade flightShadowCaster out over 60ms in lockstep with Metal's 80ms
        // matching tinted shadow so the elevation stays continuous with zero double-shadow.
        let exactArt = resolvedFullCoverRect()
        let exactCorner = resolvedFullCoverCorner(for: exactArt)
        let exactShadow = resolvedFullCoverShadowOpacity()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        applyFlightCover(rect: exactArt, cornerRadius: exactCorner, shadowOpacity: exactShadow)
        CATransaction.commit()
        if exactShadow > 0.005 {
            UIView.animate(withDuration: 0.06, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
                self.flightShadowCaster.alpha = 0
            }
        }

        awaitingOpenHandoff = true
        onTransitionPhase?("open", 1)
        npSurface?.requestFrame()

        // Safety timeout in case Go's CoverVisible snapshot is delayed; normally
        // cleared immediately in apply(player:track:) once CoverVisible == true.
        openHandoffWorkItem?.cancel()
        let work = DispatchWorkItem { [weak self] in
            guard let self, self.isOpen, !self.isClosing, !self.isTransitioning else { return }
            self.awaitingOpenHandoff = false
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            self.flightCoverShadow.isHidden = true
            CATransaction.commit()
        }
        openHandoffWorkItem = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.12, execute: work)
    }

    private func applyExpandedRestingState() {
        openHandoffWorkItem?.cancel()
        openHandoffWorkItem = nil
        awaitingOpenHandoff = false
        isTransitioning = false
        isClosing = false
        isInteractiveOpening = false
        isOpen = true
        currentDragY = 0
        sheetClipView.isHidden = false
        sheetClipView.accessibilityViewIsModal = true
        sheetClipView.alpha = 1
        sheetClipView.frame = bounds
        sheetClipView.layer.cornerRadius = 0
        syncBackdropFrames()
        npHolderView.transform = .identity
        npHolderView.frame = bounds
        npHolderView.alpha = 1
        glassOverlay.frame = bounds
        glassOverlay.alpha = 1
        flightCoverShadow.isHidden = true
        applyUnderlayProgress(1)
    }

    private func finishClosedState(triggerCatch: Bool) {
        isTransitioning = false
        isClosing = false
        isInteractiveOpening = false
        isBouncingBack = false
        isOpen = false
        currentDragY = 0

        // Atomic swap: reveal miniArtworkView and hide flightCoverShadow in one CATransaction!
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        dockView?.setMiniPlayerHiddenForFlight(false)
        dockView?.setMiniArtworkHiddenForFlight(false)
        flightCoverShadow.isHidden = true
        sheetClipView.accessibilityViewIsModal = false
        sheetClipView.isHidden = true
        sheetClipView.alpha = 1
        npHolderView.transform = .identity
        npHolderView.frame = bounds
        npHolderView.alpha = 1
        glassOverlay.frame = bounds
        glassOverlay.alpha = 1
        applyUnderlayProgress(0)
        CATransaction.commit()

        setLightStatusBar(false)
        if triggerCatch {
            dockView?.triggerGlassCatch()
        }
        onTransitionPhase?("closed", 0)
    }

    private func applyUnderlayProgress(_ k: CGFloat) {
        let clamped = max(0, min(1, k))
        underlayDimView.alpha = 0.32 * clamped
        if let rootView = superview {
            rootView.backgroundColor = clamped > 0.005 ? .black : .systemBackground
        }
        guard let underlay = underlayView else { return }
        if player.reduceMotion {
            underlay.transform = .identity
            underlay.layer.cornerRadius = 0
            return
        }
        let s = lerp(1.0, 0.92, clamped)
        let yShift = lerp(0, bounds.width > bounds.height ? 6.0 : 10.0, clamped)
        underlay.transform = CGAffineTransform(translationX: 0, y: yShift).scaledBy(x: s, y: s)
        underlay.layer.cornerCurve = .continuous
        underlay.layer.cornerRadius = lerp(0, 14, clamped)
        underlay.clipsToBounds = clamped > 0.005
    }

    private func syncFlightVisuals() {
        let img = dockView?.currentArtworkImage
            ?? (!track.coverKey.isEmpty ? ChromeArtworkCache.shared.cached(key: track.coverKey) : nil)
            ?? (!track.coverUrl.isEmpty ? ChromeArtworkCache.shared.cached(key: track.coverUrl) : nil)
        flightCoverImage.image = img
        flightCoverImage.backgroundColor = img != nil ? .clear : UIColor(white: 1, alpha: 0.08)
        sheetBackdropImage.image = img
    }

    private func resolvedCoverShadowColor(from backdropBot: UIColor) -> UIColor {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        if backdropBot.getRed(&r, green: &g, blue: &b, alpha: &a) {
            // Deep tinted shadow matching Go's phoneCoverShadowColor.
            return UIColor(red: r * 0.45, green: g * 0.45, blue: b * 0.45, alpha: 1)
        }
        return UIColor(red: 0.03, green: 0.03, blue: 0.05, alpha: 1)
    }

    private func resolvedFullCoverShadowOpacity() -> Float {
        if player.retroStyle || player.coverBleed { return 0 }
        if player.coverThumb { return 0.22 }
        return track.playing ? 0.28 : 0.15
    }

    private func applyFlightCover(rect: CGRect, cornerRadius: CGFloat, shadowOpacity: Float) {
        flightCoverShadow.frame = rect
        flightCoverImage.frame = flightCoverShadow.bounds
        flightCoverImage.layer.cornerRadius = cornerRadius

        // Match Go's bottom-weighted tinted elevation shadow (playing: 0,18,34,-16;
        // paused: 0,10,22,-12) so zero dark rim bleeds around the sides or top.
        let playing = track.playing || player.coverBleed
        let spreadInset: CGFloat
        let shadowY: CGFloat
        let shadowRad: CGFloat
        if player.coverThumb {
            spreadInset = min(5, rect.width * 0.14)
            shadowY = 4
            shadowRad = 6
        } else if playing {
            spreadInset = min(16, rect.width * 0.18)
            shadowY = 18
            shadowRad = 17
        } else {
            spreadInset = min(12, rect.width * 0.16)
            shadowY = 10
            shadowRad = 11
        }
        flightShadowCaster.frame = flightCoverShadow.bounds.insetBy(dx: spreadInset, dy: spreadInset)
        flightShadowCaster.layer.cornerRadius = max(0, cornerRadius - spreadInset * 0.35)
        flightShadowCaster.layer.shadowOffset = CGSize(width: 0, height: shadowY)
        flightShadowCaster.layer.shadowRadius = shadowRad
        flightShadowCaster.layer.shadowOpacity = 1
        flightShadowCaster.alpha = CGFloat(max(0, min(1, shadowOpacity)))
    }

    private func resolvedMiniFrame() -> CGRect {
        let coordHost = underlayView ?? self
        if let f = dockView?.miniPlayerFrame(in: coordHost), f.width > 40, f.height > 20 {
            return f
        }
        let safeB = window?.safeAreaInsets.bottom ?? safeAreaInsets.bottom
        let w = min(bounds.width - 32, 560)
        return CGRect(x: (bounds.width - w) * 0.5, y: bounds.height - max(10, safeB - 14) - 58 - 8 - 56, width: w, height: 56)
    }

    private func resolvedMiniArtFrame(miniFrame: CGRect) -> CGRect {
        let coordHost = underlayView ?? self
        if let f = dockView?.miniArtworkFrame(in: coordHost), f.width > 10, f.height > 10 {
            return f
        }
        let sz: CGFloat = dockView?.dock.inline == true ? 36 : 40
        let pad: CGFloat = dockView?.dock.inline == true ? 8 : 10
        return CGRect(x: miniFrame.minX + pad, y: miniFrame.midY - sz * 0.5, width: sz, height: sz)
    }

    private func resolvedFullCoverCorner(for rect: CGRect) -> CGFloat {
        if player.coverThumb { return 8 }
        // A full-bleed cover lands square on the window's top.
        if player.coverBleed { return 0 }
        if !track.playing {
            return min(18 * 0.9, rect.width * 0.057)
        }
        return min(18, rect.width * 0.057)
    }

    private func resolvedFullCoverRect() -> CGRect {
        var r: CGRect
        if player.coverRect.width > 20, player.coverRect.height > 20 {
            r = player.coverRect
        } else if player.coverBleed && bounds.width <= bounds.height {
            // Portrait full-bleed motion cover sits flush across the window's top (matching bleedRects).
            let ch = max(min(bounds.width, bounds.height), min(bounds.width * 1.22, bounds.height * 0.56))
            r = CGRect(x: 0, y: 0, width: bounds.width, height: ch)
        } else {
            let safeT = window?.safeAreaInsets.top ?? safeAreaInsets.top
            let safeB = window?.safeAreaInsets.bottom ?? safeAreaInsets.bottom
            let safeL = window?.safeAreaInsets.left ?? safeAreaInsets.left
            let safeR = window?.safeAreaInsets.right ?? safeAreaInsets.right
            let usableW = bounds.width - safeL - safeR
            let usableH = bounds.height - safeT - safeB

            if bounds.width > bounds.height {
                // Landscape Apple Music left-column artwork fallback
                let pad = min(28, max(18, usableW * 0.062))
                let contentW = usableW - 2 * pad
                let leftMaxW = min(max(240, contentW * 0.42), 380)
                let size = min(leftMaxW, max(120, usableH - 184))
                let side = max(size, min(leftMaxW, 270))
                let x = safeL + pad + (side - size) * 0.5
                let y = safeT + 30
                r = CGRect(x: x, y: y, width: size, height: size)
            } else {
                // Portrait fallback matching phonePortraitPlayer's exact Spacer centering.
                let pad = min(28, max(18, usableW * 0.062))
                let contentW = usableW - 2 * pad
                let compact = usableH < 700
                let size: CGFloat = compact
                    ? max(120, min(contentW - 24, usableH * 0.40, 360))
                    : max(120, min(contentW, usableH * 0.42, 460))
                let controlsH: CGFloat = compact ? 182 : 196
                let fixedBelowHandle = size + 48 + 10 + controlsH + 12
                let freeSpace = max(36, usableH - 4 - 28 - fixedBelowHandle)
                let topSpacer = max(16, freeSpace * 0.5 - 2)
                let coverY = safeT + 4 + 28 + topSpacer
                r = CGRect(x: safeL + (usableW - size) * 0.5, y: coverY, width: size, height: size)
            }
        }
        // Apply Go's 0.90x paused breathing scale consistently to BOTH measured
        // and fallback cover rects so paused opens never jump 10% on handoff.
        if !player.coverThumb && !player.coverBleed && !track.playing {
            r = CGRect(x: r.minX + r.width * 0.05, y: r.minY + r.height * 0.05, width: r.width * 0.9, height: r.height * 0.9)
        }
        return r
    }

    private func lerp(_ a: CGFloat, _ b: CGFloat, _ t: CGFloat) -> CGFloat {
        a + (b - a) * t
    }

    private func lerpRect(_ a: CGRect, _ b: CGRect, _ t: CGFloat) -> CGRect {
        CGRect(
            x: lerp(a.minX, b.minX, t),
            y: lerp(a.minY, b.minY, t),
            width: lerp(a.width, b.width, t),
            height: lerp(a.height, b.height, t)
        )
    }

    private func smoothstep(_ lo: CGFloat, _ hi: CGFloat, _ x: CGFloat) -> CGFloat {
        let t = max(0, min(1, (x - lo) / max(0.0001, hi - lo)))
        return t * t * (3 - 2 * t)
    }
}

private final class ChromeGradientView: UIView {
    override class var layerClass: AnyClass { CAGradientLayer.self }
    var gradientLayer: CAGradientLayer { layer as! CAGradientLayer }
}
