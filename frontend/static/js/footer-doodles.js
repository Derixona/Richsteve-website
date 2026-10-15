/*
 * The footer doodle: a hand that draws the icon set, one stroke at a time.
 *
 * ===========================================================================
 * WHERE THIS RUNS, AND WHERE IT CANNOT
 * ===========================================================================
 *
 * This script is loaded by layout.html -- the public layout -- and it does
 * nothing at all unless it finds ALL THREE of #footerDoodleArt, #footerDoodle
 * and #footerDoodleHand on the page. Those live in one component, the
 * footer's .ftr-doodle block, and nothing else on the site renders them.
 *
 * The hand it moves is an <img> inside .ftr-doodle, .ftr-doodle is
 * position:relative with overflow:hidden, and every coordinate below is
 * resolved from that element's own bounding box. So the hand is confined to
 * the footer doodle panel by construction:
 *
 *   - it cannot follow the cursor, because this file never reads a pointer
 *     event or a mouse position -- there is no mousemove listener anywhere in
 *     it, and no code path that accepts an x/y from outside;
 *   - it cannot wander over the page, because the only thing that positions
 *     it is a transform whose inputs are points sampled off the SVG paths in
 *     the same panel;
 *   - it cannot cover the logo, the contact details, the motto or the
 *     copyright, because those are siblings of .ftr-doodle, not descendants,
 *     and an absolutely-positioned child cannot paint outside a clipping
 *     ancestor.
 *
 * ===========================================================================
 * WHY THE PATHS ARE NOT IN THIS FILE
 * ===========================================================================
 *
 * They are in the markup, as real <path> elements inside <g data-doodle="...">
 * groups, in drawing order. This script reads them out of the DOM, which is
 * what keeps the illustration working without JavaScript: the artwork is
 * ordinary SVG in the document, and everything below is decoration on top of
 * it. If this file fails to load, 404s, or is blocked, the visitor simply sees
 * the finished doodle.
 *
 * The animation is therefore the REVERSE of the illustration: every stroke is
 * hidden again with stroke-dasharray, then revealed by walking
 * stroke-dashoffset to zero while the pen tip is carried along the same path
 * with getPointAtLength. The line is drawn, not faded in -- the tip and the
 * growing end of the stroke are the same point on the same path, every frame.
 *
 * ===========================================================================
 * ORDER, AND THE PEN LIFT
 * ===========================================================================
 *
 * Order is DOM order: paper plane, musical notes, house, star, clock, smiling
 * face, flower, eye, heart, sparkle. Each <g> is one doodle and each <path>
 * inside it is one stroke, so a shape with several strokes is completed before
 * the hand moves on. Between two strokes the hand TRAVELS and the pen is
 * lifted: the travel is a straight interpolation of the hand's position only,
 * never a line drawn into the artwork, so no stray stroke joins them.
 *
 * ===========================================================================
 * WHEN IT IS NOT RUNNING
 * ===========================================================================
 *
 *   - prefers-reduced-motion: reduce  -> this file returns immediately and the
 *     doodle stays as the markup renders it: fully drawn, hand at rest. The
 *     preference is re-checked if it changes while the page is open.
 *   - the footer is scrolled out of view, or the tab is hidden -> the loop is
 *     suspended rather than left spinning a requestAnimationFrame. The
 *     IntersectionObserver below is the only thing that starts it.
 *   - a path reports no length (a browser that cannot measure it, or geometry
 *     that failed to parse) -> that stroke is left drawn and skipped, and if
 *     NOT ONE path can be measured the script returns having changed nothing,
 *     so the failure mode is the static illustration and never a blank panel.
 */

(function () {
  "use strict";

  var art = document.getElementById("footerDoodleArt");
  var stage = document.getElementById("footerDoodle");
  var hand = document.getElementById("footerDoodleHand");

  // All three or nothing: this component is the script's entire subject.
  if (!art || !stage || !hand) return;

  // ---------------------------------------------------------------------
  // Geometry
  // ---------------------------------------------------------------------

  // The pen tip inside footer-hand.svg, as a fraction of that image's own
  // box. The tip is the anchor: it is the point that is placed ON the drawing
  // path, and the hand is drawn around it (viewBox 0 0 230 160, tip at the
  // far left, so the hand trails to the right of whatever it is drawing).
  // Expressed as fractions rather than pixels so it survives the image being
  // resized by CSS.
  var HAND_TIP = { x: 0.027, y: 0.665 };

  // How long a stroke takes, in milliseconds, from its own length in SVG user
  // units. Length-relative rather than uniform, so a long sweep reads as a
  // long sweep and the pupils in the smiling face are not drawn at the same
  // speed as the clock face. Clamped at both ends so no single stroke stalls
  // the loop or flickers past.
  var DRAW_MS_PER_UNIT = 14;
  var DRAW_MS_MIN = 200;
  var DRAW_MS_MAX = 900;

  // Travelling between two strokes, and the pause between two loops.
  var TRAVEL_MS = 320;
  var LOOP_PAUSE_MS = 1500;

  // The most the hand is ever allowed to tilt off its resting angle. A pen
  // that snapped to the exact tangent would turn upside down whenever a
  // stroke doubles back, which reads as a glitch rather than as drawing; a
  // wrist that leans is what the eye expects.
  var MAX_TILT = 34;
  // The stroke's direction is sampled a little either side of the tip, rather
  // than from the tip alone, so a momentary zero-length step at the end of a
  // curve cannot spin the hand.
  var TANGENT_PROBE = 1.2;

  var stages = []; // [{ name, paths: [{ el, length }] }], in drawing order
  var ops = []; // the flat script of the animation: move / draw / pause
  var opIndex = 0;
  var opStart = 0;
  var rafId = 0;
  var running = false;
  var visible = false;

  var handW = 0;
  var handH = 0;
  var tipX = 0;
  var tipY = 0;

  // Where the hand image's own top-left corner sits inside .ftr-doodle before
  // any transform is applied, taken from offsetLeft/offsetTop.
  //
  // THIS IS NOT OPTIONAL. The hand is placed with `left`/`top` percentages in
  // the stylesheet, so its untransformed corner is somewhere in the middle of
  // the panel rather than at the panel's origin. The points sampled off the
  // SVG paths are measured from the PANEL's corner, so without subtracting
  // this the tip would land a constant offset away from every stroke -- the
  // whole animation would draw beside the line it is following.
  // offsetLeft/offsetTop are unaffected by transforms, so they stay valid for
  // the life of the measurement.
  var baseX = 0;
  var baseY = 0;

  // The angle the hand is currently leaning at. Carried across a travel so
  // the hand does not snap upright the moment the pen leaves the paper.
  var currentTilt = 0;

  // How far into the current operation the loop was when the tab was hidden,
  // so resuming does not skip or restart it.
  var pausedElapsed = 0;

  // ---------------------------------------------------------------------
  // Collecting the strokes
  // ---------------------------------------------------------------------

  function collect() {
    var groups = art.querySelectorAll("g[data-doodle]");
    for (var g = 0; g < groups.length; g++) {
      var stageEntry = {
        name: groups[g].getAttribute("data-doodle") || "",
        paths: [],
      };
      var paths = groups[g].querySelectorAll("path");

      for (var p = 0; p < paths.length; p++) {
        var length = 0;
        try {
          length = paths[p].getTotalLength();
        } catch (error) {
          length = 0;
        }
        // A path that reports no usable length cannot be hidden and revealed,
        // so it is left exactly as the markup draws it.
        if (!length || !isFinite(length)) continue;
        stageEntry.paths.push({ el: paths[p], length: length });
      }

      if (stageEntry.paths.length) stages.push(stageEntry);
    }
  }

  // ---------------------------------------------------------------------
  // The script of operations
  // ---------------------------------------------------------------------

  function buildOps() {
    ops = [];

    for (var s = 0; s < stages.length; s++) {
      for (var i = 0; i < stages[s].paths.length; i++) {
        // The pen is lifted and carried to the next stroke at the start of
        // every stroke but the very first -- including between the strokes of
        // one shape, which is what stops the strokes of, say, the clock face
        // being joined by a line that nobody drew.
        if (s > 0 || i > 0) {
          ops.push({ type: "travel", stage: s, stroke: i, duration: TRAVEL_MS });
        }

        var length = stages[s].paths[i].length;
        var duration = Math.round(length * DRAW_MS_PER_UNIT);
        if (duration < DRAW_MS_MIN) duration = DRAW_MS_MIN;
        if (duration > DRAW_MS_MAX) duration = DRAW_MS_MAX;

        ops.push({
          type: "draw",
          stage: s,
          stroke: i,
          duration: duration,
        });
      }
    }

    // Hold the finished drawing for a beat before wiping it and starting over,
    // so the loop reads as "there it is" rather than as a glitch and a repeat.
    ops.push({ type: "pause", duration: LOOP_PAUSE_MS });
  }

  // ---------------------------------------------------------------------
  // Hiding and revealing
  // ---------------------------------------------------------------------

  function hideAll() {
    for (var s = 0; s < stages.length; s++) {
      for (var i = 0; i < stages[s].paths.length; i++) {
        var path = stages[s].paths[i];
        // A single dash as long as the path, offset by its own length, leaves
        // the whole stroke in the gap: invisible, but still laid out and still
        // measurable, which is what lets it be revealed below.
        path.el.style.strokeDasharray = path.length + " " + path.length;
        path.el.style.strokeDashoffset = path.length;
      }
    }
  }

  function clearInlineDash() {
    for (var s = 0; s < stages.length; s++) {
      for (var i = 0; i < stages[s].paths.length; i++) {
        stages[s].paths[i].el.style.strokeDasharray = "";
        stages[s].paths[i].el.style.strokeDashoffset = "";
      }
    }
  }

  function reveal(path, distance) {
    path.el.style.strokeDashoffset = path.length - distance;
  }

  // ---------------------------------------------------------------------
  // The hand
  // ---------------------------------------------------------------------

  function measureHand() {
    handW = hand.offsetWidth || 0;
    handH = hand.offsetHeight || 0;
    tipX = handW * HAND_TIP.x;
    tipY = handH * HAND_TIP.y;

    // offsetLeft/offsetTop are relative to .ftr-doodle, which is the nearest
    // positioned ancestor -- the same box toStage() measures against.
    baseX = hand.offsetLeft || 0;
    baseY = hand.offsetTop || 0;

    // Set from the same constants the maths above uses, so the pivot can
    // never drift away from the tip the position is calculated against.
    hand.style.transformOrigin =
      HAND_TIP.x * 100 + "% " + HAND_TIP.y * 100 + "%";
  }

  // A point in the SVG's own coordinates -> pixels inside .ftr-doodle.
  //
  // getScreenCTM is the whole of the mapping: it already accounts for the
  // viewBox, how the SVG has been scaled to its container, and where the
  // container is on screen, so the same three lines are correct at every
  // breakpoint without a single hard-coded scale factor.
  function toStage(point) {
    var matrix = art.getScreenCTM();
    if (!matrix) return null;

    var box = stage.getBoundingClientRect();
    return {
      x: matrix.a * point.x + matrix.c * point.y + matrix.e - box.left,
      y: matrix.b * point.x + matrix.d * point.y + matrix.f - box.top,
    };
  }

  function pointAt(path, distance) {
    var clamped = Math.max(0, Math.min(path.length, distance));
    return path.el.getPointAtLength(clamped);
  }

  // How far round the hand should be leaning while the tip is at `distance`
  // along this stroke.
  function tiltFor(path, distance) {
    var behind = pointAt(path, distance - TANGENT_PROBE);
    var ahead = pointAt(path, distance + TANGENT_PROBE);

    var degrees =
      (Math.atan2(ahead.y - behind.y, ahead.x - behind.x) * 180) / Math.PI;

    // The pen lies along the path, and it points LEFT out of the hand, so a
    // stroke drawn leftwards is the hand's resting angle (0).
    var tilt = degrees - 180;

    while (tilt > 180) tilt -= 360;
    while (tilt < -180) tilt += 360;

    // Fold the far half of the circle back on itself. Without this, a stroke
    // drawn rightwards asks for a 180 degree turn and the hand spends half of
    // every doodle upside down.
    if (tilt < -90) tilt += 180;
    else if (tilt > 90) tilt -= 180;

    if (tilt > MAX_TILT) tilt = MAX_TILT;
    if (tilt < -MAX_TILT) tilt = -MAX_TILT;

    return tilt;
  }

  function placeHand(point, degrees) {
    // `point` is measured from the panel's corner; the transform is measured
    // from the image's own corner. Subtracting baseX/baseY and then the tip's
    // offset inside the image is what puts the TIP -- not the image -- on the
    // stroke, with the rotation pivoting about that same tip.
    hand.style.transform =
      "translate(" +
      (point.x - baseX - tipX) +
      "px, " +
      (point.y - baseY - tipY) +
      "px) rotate(" +
      degrees +
      "deg)";
  }

  // Where the tip currently is, in .ftr-doodle's coordinates. Only ever used
  // as the starting point of a travel; nothing outside this file feeds it.
  var tipPosition = { x: 0, y: 0 };

  function startOf(stageIndex, strokeIndex) {
    return toStage(pointAt(stages[stageIndex].paths[strokeIndex], 0));
  }

  // ---------------------------------------------------------------------
  // Running the script
  // ---------------------------------------------------------------------

  function ease(t) {
    // Smoothstep: the hand accelerates away from a stroke and settles onto
    // the next one, instead of starting and stopping like a machine.
    return t * t * (3 - 2 * t);
  }

  function tick(now) {
    if (!running) return;

    if (!opStart) opStart = now;

    var op = ops[opIndex];
    var progress = op.duration > 0 ? (now - opStart) / op.duration : 1;
    if (progress > 1) progress = 1;

    if (op.type === "draw") {
      var path = stages[op.stage].paths[op.stroke];
      var distance = path.length * progress;

      reveal(path, distance);

      var point = toStage(pointAt(path, distance));
      if (point) {
        currentTilt = tiltFor(path, distance);
        placeHand(point, currentTilt);
        tipPosition = point;
      }
    } else if (op.type === "travel") {
      var target = startOf(op.stage, op.stroke);
      if (target) {
        // The pen is up: the hand moves and nothing is drawn. `from` is the
        // tip's own last position, so the travel always starts where the hand
        // actually is, whatever op preceded it.
        if (!op.from) {
          op.from = { x: tipPosition.x, y: tipPosition.y };
        }
        var eased = ease(progress);
        var moved = {
          x: op.from.x + (target.x - op.from.x) * eased,
          y: op.from.y + (target.y - op.from.y) * eased,
        };
        // No rotation change while travelling: the hand keeps the angle it
        // left the last stroke at, which is what a wrist does.
        placeHand(moved, currentTilt);
        tipPosition = moved;

        if (progress >= 1) {
          tipPosition = target;
          op.from = null;
        }
      }
    }

    if (progress >= 1) {
      opIndex++;
      opStart = 0;

      if (opIndex >= ops.length) {
        // Wipe and go again. The hand is about to be carried back across the
        // panel to the first doodle, so it is faded out for that jump and
        // back in on the first stroke rather than flicking across.
        opIndex = 0;
        hideAll();
        hand.style.opacity = "0";
        window.requestAnimationFrame(function () {
          hand.style.opacity = "1";
        });
      }
    }

    rafId = window.requestAnimationFrame(tick);
  }

  function start() {
    if (running) return;
    running = true;
    measureHand();
    hideAll();
    opIndex = 0;
    opStart = 0;

    // The hand's resting place (set in CSS) is not on the first stroke, so it
    // is faded out before it is carried in, rather than jumping across the
    // panel on the first frame.
    hand.style.opacity = "0";
    window.requestAnimationFrame(function () {
      hand.style.opacity = "1";
    });

    rafId = window.requestAnimationFrame(tick);
  }

  function stop() {
    if (!running) return;
    running = false;
    if (rafId) window.cancelAnimationFrame(rafId);
    rafId = 0;

    // Hand the panel back exactly as the stylesheet describes it: every
    // stroke drawn, hand at rest. This is also what the page shows if the
    // observer never fires again.
    clearInlineDash();
    hand.style.transform = "";
    hand.style.opacity = "";
  }

  // ---------------------------------------------------------------------
  // Reduced motion
  // ---------------------------------------------------------------------

  var motionQuery =
    window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)");

  if (motionQuery && motionQuery.matches) {
    // Nothing is hidden, nothing is moved. The markup's doodle is the whole
    // illustration and it is already correct.
    return;
  }

  // ---------------------------------------------------------------------
  // Wiring
  // ---------------------------------------------------------------------

  collect();
  buildOps();

  // Not one measurable path: change nothing, leave the static doodle alone.
  if (!stages.length || !ops.length) return;

  if (motionQuery && motionQuery.addEventListener) {
    motionQuery.addEventListener("change", function (event) {
      if (event.matches) {
        stop();
      } else if (visible) {
        start();
      }
    });
  }

  var resizeTimer = 0;
  window.addEventListener("resize", function () {
    // Re-measure on the next frame rather than on every resize event, and only
    // while the animation is actually on screen.
    if (!running) return;
    window.clearTimeout(resizeTimer);
    resizeTimer = window.setTimeout(measureHand, 120);
  });

  document.addEventListener("visibilitychange", function () {
    if (document.hidden) {
      // Remember how far into the current operation the loop had got, so
      // coming back to the tab carries on from there instead of skipping to
      // the end of the stroke or restarting it.
      if (running && opStart) pausedElapsed = performance.now() - opStart;
      if (rafId) window.cancelAnimationFrame(rafId);
      rafId = 0;
    } else if (running) {
      if (opStart) opStart = performance.now() - pausedElapsed;
      rafId = window.requestAnimationFrame(tick);
    }
  });

  if (!("IntersectionObserver" in window)) {
    // No observer available: run it, but only the once the page is otherwise
    // settled, so it can never be what delays first paint.
    window.addEventListener("load", start);
    return;
  }

  var observer = new IntersectionObserver(
    function (entries) {
      for (var i = 0; i < entries.length; i++) {
        visible = entries[i].isIntersecting;
        if (visible) start();
        else stop();
      }
    },
    { threshold: 0.25 },
  );

  observer.observe(stage);
})();
