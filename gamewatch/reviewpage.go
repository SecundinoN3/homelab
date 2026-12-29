package main

import "html/template"

var reviewPage = template.Must(template.New("review").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Game review</title>
<style>
:root { color-scheme: dark; --bg: #16191d; --panel: #20252b; --text: #e8eaed; --dim: #9aa4af; --light: #d9dee4; --dark: #5f7f9c }
* { box-sizing: border-box }
body { margin: 0; background: var(--bg); color: var(--text); font: 16px/1.45 system-ui }
a { color: #8ec5ff }
main { max-width: 76rem; margin: 0 auto; padding: 1rem; display: grid; grid-template-columns: minmax(0, 1fr) 25rem; gap: 1.25rem }
header { grid-column: 1 / -1; display: flex; flex-wrap: wrap; gap: .3rem 1.2rem; align-items: baseline }
header h1 { font-size: 1.15rem; margin: 0 }
header span { color: var(--dim) }
.play { width: min(100%, calc(100vh - 11rem)); min-width: 17rem }
.who { display: flex; justify-content: space-between; padding: .35rem 0 .35rem 2rem }
.row { display: flex; gap: .5rem }
#bar { width: 1.5rem; background: #0c0e10; border-radius: 4px; overflow: hidden; display: flex; flex-direction: column; justify-content: flex-end }
#bar.flip { justify-content: flex-start }
#fill { background: #f3f4f5; transition: height .25s }
#wrap { position: relative; flex: 1; aspect-ratio: 1; container-type: inline-size }
#squares { display: grid; grid-template: repeat(8, 1fr) / repeat(8, 1fr); height: 100%; border-radius: 4px; overflow: hidden }
.sq { position: relative; display: grid; place-items: center; font: 10cqw/1 "Segoe UI Symbol", "Noto Sans Symbols 2", "DejaVu Sans", serif; user-select: none; min-width: 0; min-height: 0 }
.sq.l { background: var(--light) }
.sq.d { background: var(--dark) }
.sq.on::before { content: ""; position: absolute; inset: 0; background: var(--mark, #e9c84a); opacity: .5 }
.sq b { font-weight: 400; position: relative }
.w { color: #fff; -webkit-text-stroke: .22cqw #1b1f24; paint-order: stroke fill }
.b { color: #1b1f24 }
.sq i { position: absolute; font: 600 1.9cqw system-ui; color: #22303c; left: 4%; top: 3% }
.sq i.f { left: auto; top: auto; right: 5%; bottom: 3% }
.badge { position: absolute; z-index: 3; right: 1%; top: 1%; width: 4.4cqw; height: 4.4cqw; border-radius: 50%; display: grid; place-items: center; font: 700 2.3cqw system-ui; color: #fff }
#arrow { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none }
.keys { display: flex; flex-wrap: wrap; gap: .4rem; padding: .7rem 0 0 2rem }
button { font: inherit; color: inherit; background: #2f363e; border: 0; border-radius: 6px; padding: .45rem .8rem; cursor: pointer }
button:hover { background: #3b444e }
button:disabled { opacity: .4; cursor: default }
aside { display: flex; flex-direction: column; gap: 1rem; min-width: 0 }
.panel { background: var(--panel); border-radius: 10px; padding: .9rem }
#coach { min-height: 7.5rem }
#coach p { margin: .35rem 0 0 }
#coach strong { font-size: 1.1rem }
#graph { width: 100%; height: 5.5rem; display: block; cursor: pointer; border-radius: 6px; background: #0c0e10 }
table { width: 100%; border-collapse: collapse }
td, th { padding: .16rem .3rem; text-align: center; font-weight: 400 }
td:first-child, th:first-child { text-align: left }
.acc td { font-size: 1.3rem; font-weight: 700 }
#moves { max-height: 19rem; overflow: auto; display: grid; grid-template-columns: 2.4rem 1fr 1fr; gap: 1px .2rem; align-items: center }
#moves span { color: var(--dim) }
#moves button { background: none; text-align: left; padding: .18rem .5rem }
#moves button.now { background: #3f4a55 }
@media (max-width: 860px) { main { grid-template-columns: minmax(0, 1fr) } .play { width: 100% } .who, .keys { padding-left: 0 } }
</style>
<main>
<header><a href="/">All games</a><h1 id="title"></h1><span id="about"></span><a id="link" target="_blank" rel="noopener">Open on Chess.com</a></header>
<div class="play">
<div class="who" id="top"></div>
<div class="row"><div id="bar"><div id="fill"></div></div><div id="wrap"><div id="squares"></div><svg id="arrow" viewBox="0 0 8 8"></svg></div></div>
<div class="who" id="bottom"></div>
<div class="keys">
<button id="first">Start</button><button id="back">Back</button><button id="next">Next</button><button id="last">End</button>
<button id="error">Next mistake</button><button id="line">Show best line</button><button id="flip">Flip</button>
</div>
</div>
<aside>
<div class="panel" id="coach"></div>
<svg id="graph" viewBox="0 0 100 100" preserveAspectRatio="none"></svg>
<div class="panel"><table id="totals"></table></div>
<div class="panel"><div id="moves"></div></div>
</aside>
</main>
<script>
const game = {{.}};
const kinds = {
  brilliant: ["Brilliant", "!!", "#1fb5a8"], great: ["Great", "!", "#4c8fd6"], best: ["Best", "\u2605", "#5f9e3f"],
  excellent: ["Excellent", "\u2713", "#79a85a"], good: ["Good", "\u2022", "#8c9f7a"], book: ["Book", "B", "#a5825f"],
  inaccuracy: ["Inaccuracy", "?!", "#d9a514"], mistake: ["Mistake", "?", "#dd7c2c"],
  miss: ["Missed chance", "\u00d7", "#d9605a"], blunder: ["Blunder", "??", "#c9302c"]
};
const errors = ["inaccuracy", "mistake", "miss", "blunder"];
const glyphs = { k: "\u265a", q: "\u265b", r: "\u265c", b: "\u265d", n: "\u265e", p: "\u265f" };
const el = id => document.getElementById(id);
let at = 0, flipped = game.color === "black", trail = null, trailAt = 0;

function make(tag, text, css) {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (css) e.className = css;
  return e;
}
function place(square) {
  const file = square.charCodeAt(0) - 97, rank = 8 - Number(square[1]);
  return flipped ? [7 - file, 7 - rank] : [file, rank];
}
function scoreText(s) {
  if (s.forced) return s.mate === 0 ? "Checkmate" : (s.mate > 0 ? "+M" : "-M") + Math.abs(s.mate);
  return (s.pawns > 0 ? "+" : "") + (s.pawns / 100).toFixed(1);
}
function numbered(index, san) {
  return (Math.floor(index / 2) + 1) + (index % 2 ? "... " : ". ") + san;
}
function drawBoard(fen, uci, kind) {
  const cells = [];
  fen.split(" ")[0].split("/").forEach(row => {
    for (const c of row) {
      if (c >= "1" && c <= "8") for (let i = 0; i < Number(c); i++) cells.push("");
      else cells.push(c);
    }
  });
  const squares = el("squares");
  squares.replaceChildren();
  for (let i = 0; i < 64; i++) {
    const n = flipped ? 63 - i : i, file = n % 8, rank = 8 - Math.floor(n / 8);
    const name = "abcdefgh"[file] + rank;
    const sq = make("div", undefined, "sq " + ((file + rank) % 2 ? "d" : "l"));
    if (uci && (uci.slice(0, 2) === name || uci.slice(2, 4) === name)) {
      sq.classList.add("on");
      if (kind) sq.style.setProperty("--mark", kinds[kind][2]);
    }
    if (i % 8 === 0) sq.append(make("i", rank));
    if (i > 55) sq.append(make("i", "abcdefgh"[file], "f"));
    const p = cells[n];
    if (p) sq.append(make("b", glyphs[p.toLowerCase()] + "\ufe0e", p === p.toUpperCase() ? "w" : "b"));
    if (kind && uci.slice(2, 4) === name) {
      const badge = make("div", kinds[kind][1], "badge");
      badge.style.background = kinds[kind][2];
      sq.append(badge);
    }
    squares.append(sq);
  }
}
function drawArrow(uci) {
  el("arrow").innerHTML = "";
  if (!uci) return;
  const [ax, ay] = place(uci.slice(0, 2)), [bx, by] = place(uci.slice(2, 4));
  const length = Math.hypot(bx - ax, by - ay), dx = (bx - ax) / length, dy = (by - ay) / length;
  const x = bx + .5, y = by + .5, nx = x - dx * .36, ny = y - dy * .36;
  const shape = document.createElementNS("http://www.w3.org/2000/svg", "path");
  shape.setAttribute("d", "M" + (ax + .5 + dx * .3) + " " + (ay + .5 + dy * .3) + "L" + nx + " " + ny +
    "M" + x + " " + y + "L" + (nx - dy * .17) + " " + (ny + dx * .17) + "L" + (nx + dy * .17) + " " + (ny - dx * .17) + "Z");
  shape.setAttribute("stroke", "#3fa34d");
  shape.setAttribute("stroke-width", ".15");
  shape.setAttribute("fill", "#3fa34d");
  shape.setAttribute("opacity", ".85");
  el("arrow").append(shape);
}
function explain(m, index) {
  const lost = m.before - m.after, bestMove = m.best.length ? m.best[0].san : "";
  const reply = game.moves[index + 1], answer = reply && reply.best.length ? reply.best[0].san : "";
  const drop = (index % 2 ? "Black" : "White") + "'s winning chances went from " + Math.round(m.before) + "% to " + Math.round(m.after) + "%.";
  if (m.kind === "book") return ["A known opening move."];
  if (m.kind === "brilliant") return ["It gives up material and still comes out well."];
  if (m.kind === "great") return ["The only strong move here. Everything else was clearly worse."];
  if (m.kind === "best") return ["Stockfish's top choice."];
  if (m.kind === "excellent" || m.kind === "good") return [bestMove ? "A solid move. " + bestMove + " was slightly better." : "A solid move."];
  const text = [];
  if (m.kind === "miss") text.push("The other side had just slipped, and this lets them off.");
  text.push(drop);
  if (bestMove) text.push("Better was " + bestMove + ".");
  if (answer && lost >= 10) text.push("The strongest reply is " + answer + ".");
  return text;
}
function show() {
  const m = at ? game.moves[at - 1] : null, coach = el("coach");
  coach.replaceChildren();
  if (trail) {
    const s = trail[trailAt];
    drawBoard(s.fen, s.uci);
    drawArrow("");
    coach.append(make("strong", "Best line, move " + (trailAt + 1) + " of " + trail.length));
    coach.append(make("p", trail.map((x, i) => i === trailAt ? "[" + x.san + "]" : x.san).join("  ")));
    coach.append(make("p", "Use Next and Back to step through it."));
  } else {
    drawBoard(m ? m.fen : game.start, m ? m.uci : "", m ? m.kind : "");
    drawArrow(m && m.best.length && m.best[0].uci !== m.uci && m.kind !== "book" ? m.best[0].uci : "");
    if (m) {
      const head = make("strong", numbered(at - 1, m.san) + " is " + ({ best: "the best move", book: "a book move", excellent: "excellent", good: "good", brilliant: "brilliant", great: "a great move", inaccuracy: "an inaccuracy", mistake: "a mistake", miss: "a missed chance", blunder: "a blunder" })[m.kind]);
      head.style.color = kinds[m.kind][2];
      coach.append(head, make("p", explain(m, at - 1).join(" ")), make("p", "Evaluation: " + scoreText(m.score)));
    } else {
      coach.append(make("strong", game.opening || "Game review"), make("p", "Press Next, or use the arrow keys, to step through the game."));
    }
  }
  const chance = m ? m.white : game.chance;
  el("fill").style.height = chance + "%";
  el("bar").className = flipped ? "flip" : "";
  el("bar").title = scoreText(m ? m.score : game.first);
  el("line").textContent = trail ? "Back to game" : "Show best line";
  el("line").disabled = !trail && !(m && m.best.length);
  el("first").disabled = el("back").disabled = !trail && at === 0;
  el("last").disabled = el("next").disabled = trail ? trailAt === trail.length - 1 : at === game.moves.length;
  el("error").disabled = nextError() < 0;
  document.querySelectorAll("#moves button").forEach(b => b.classList.toggle("now", Number(b.dataset.at) === at));
  const now = document.querySelector("#moves .now"), list = el("moves");
  if (now) list.scrollTop = now.offsetTop - list.offsetTop - list.clientHeight / 2;
  const marker = el("marker");
  marker.setAttribute("x1", at * 100 / Math.max(1, game.moves.length));
  marker.setAttribute("x2", at * 100 / Math.max(1, game.moves.length));
  for (const [id, who] of [["top", flipped ? game.white : game.black], ["bottom", flipped ? game.black : game.white]]) {
    el(id).replaceChildren(make("span", who.name + (who.rating ? " (" + who.rating + ")" : "")), make("span", who.accuracy.toFixed(1) + " accuracy"));
  }
}
function go(n) { trail = null; at = Math.max(0, Math.min(game.moves.length, n)); show(); }
function walk(by) {
  if (!trail) return go(at + by);
  if (by < 0 && trailAt === 0) { trail = null; return show(); }
  trailAt = Math.min(trail.length - 1, trailAt + by);
  show();
}
function nextError() {
  const mine = game.color === "white" ? 0 : 1;
  return game.moves.findIndex((m, i) => i >= at && i % 2 === mine && errors.includes(m.kind));
}
function setup() {
  el("title").textContent = game.white.name + " vs " + game.black.name;
  el("about").textContent = "You " + game.outcome + " as " + game.color + (game.speed ? ", " + game.speed : "") + (game.opening ? ", " + game.opening : "");
  el("link").href = game.url;
  const totals = el("totals"), head = make("tr");
  head.append(make("th", ""), make("th", game.white.name), make("th", game.black.name));
  const acc = make("tr", undefined, "acc");
  acc.append(make("th", "Accuracy"), make("td", game.white.accuracy.toFixed(1)), make("td", game.black.accuracy.toFixed(1)));
  totals.append(head, acc);
  for (const key in kinds) {
    const tr = make("tr"), name = make("td", kinds[key][1] + "  " + kinds[key][0]);
    name.style.color = kinds[key][2];
    tr.append(name, make("td", game.white.kinds[key] || 0), make("td", game.black.kinds[key] || 0));
    totals.append(tr);
  }
  game.moves.forEach((m, i) => {
    if (i % 2 === 0) el("moves").append(make("span", (i / 2 + 1) + "."));
    const b = make("button", m.san + (errors.includes(m.kind) || m.kind === "brilliant" || m.kind === "great" ? " " + kinds[m.kind][1] : ""));
    b.dataset.at = i + 1;
    if (errors.includes(m.kind) || m.kind === "brilliant" || m.kind === "great") b.style.color = kinds[m.kind][2];
    b.onclick = () => go(i + 1);
    el("moves").append(b);
  });
  const chances = [game.chance, ...game.moves.map(m => m.white)], wide = Math.max(1, chances.length - 1);
  const points = chances.map((c, i) => (i * 100 / wide) + "," + (100 - c)).join(" ");
  el("graph").innerHTML = '<polygon fill="#e6e8ea" points="0,100 ' + points + ' 100,100"/><line x1="0" x2="100" y1="50" y2="50" stroke="#7a858f" stroke-width="1" vector-effect="non-scaling-stroke"/><line id="marker" y1="0" y2="100" stroke="#e0503f" stroke-width="2" vector-effect="non-scaling-stroke"/>';
  el("graph").onclick = e => { const box = el("graph").getBoundingClientRect(); go(Math.round((e.clientX - box.left) / box.width * wide)); };
  el("first").onclick = () => go(0);
  el("last").onclick = () => go(game.moves.length);
  el("back").onclick = () => walk(-1);
  el("next").onclick = () => walk(1);
  el("error").onclick = () => go(nextError() + 1);
  el("flip").onclick = () => { flipped = !flipped; show(); };
  el("line").onclick = () => { if (trail) trail = null; else { trail = game.moves[at - 1].best; trailAt = 0; } show(); };
  addEventListener("keydown", e => {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (by) { e.preventDefault(); walk(by); }
  });
  show();
}
setup();
</script>
</html>
`))
