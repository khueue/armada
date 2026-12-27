// The page's script. The server works out what the tree shows. What is here is
// what belongs to one tab: the selected line, whether the archived voyages are
// folded, the filter's text, the keys, asking for the tree again, and which
// question of the server's is open and whose letters are shown.
"use strict";

const every = 3000; // as often as the terminal screen
const byId = (id) => document.getElementById(id);
const tree = byId("tree");
const filter = byId("filter");

let shown = "";      // the tree as the server last sent it
let unfolded = false;
let at = null;       // what the selected line stands for
let index = 0;       // where that line was
let gone = false;    // the server does not answer any more
let asked = 0;       // counts the requests, to drop an answer that is overtaken
let timer;
let busy = false;    // an action that this tab asked for is under way
let reading = null;  // whose letters are shown: a voyage's id, and a role or ""
let question = null; // the open question: the step, the voyage's id and the text

// spot is what a line stands for, also after the tree has changed.
function spot(line) {
	const { kind, id, role } = line.dataset;
	return { kind, id: id ?? line.parentElement.dataset.id ?? "", role: role ?? "" };
}

const same = (a, b) => a.kind === b.kind && a.id === b.id && a.role === b.role;

// lines are the tree's lines from the top, without those folded away. The
// letters may cover them all.
function lines() {
	return [...tree.querySelectorAll(".line")].filter((line) => line.dataset.kind === "fold" || !line.closest("details:not([open])"));
}

// inSight says whether the user can see the element now.
function inSight(element) {
	const { top, bottom } = element.getBoundingClientRect();
	return element.checkVisibility() && top < innerHeight && bottom > 0;
}

// outer says whether up and down stop on the line from outside a voyage. The
// governor's line has no voyage.
const outer = (line) => spot(line).kind !== "agent" || spot(line).id === "";

const current = () => tree.querySelector(".line.selected");

function select(line, scroll = true) {
	current()?.classList.remove("selected");
	if (!line) {
		showSteps();
		return;
	}
	line.classList.add("selected");
	at = spot(line);
	index = lines().indexOf(line);
	if (scroll) {
		line.scrollIntoView({ block: "nearest" });
	}
	showSteps();
}

// reselect finds the selected line in a new tree: the same one, else its
// voyage's, else the one that took its place, else the first voyage's.
function reselect() {
	const all = lines();
	const find = (want) => all.find((line) => same(spot(line), want));
	let line;
	if (at) {
		line = find(at) ?? (at.id && find({ kind: "voyage", id: at.id, role: "" }));
		if (!line && all.length) {
			line = all.slice(0, index + 1).reverse().find(outer);
		}
	}
	select(line || all.find((l) => spot(l).kind === "voyage") || all[0], false);
}

function draw(html) {
	if (html === shown) {
		return;
	}
	shown = html;
	tree.innerHTML = html;
	const fold = byId("fold");
	if (fold) {
		fold.open = unfolded;
	}
	reselect();
}

// refresh asks for the tree, and again after a while. A page that nobody sees
// does not ask. When the server does not answer it says so and stops for good:
// another program may have the port by then.
async function refresh() {
	clearTimeout(timer);
	if (gone || document.hidden) {
		return;
	}
	const mine = ++asked;
	try {
		const answer = await fetch("tree?" + new URLSearchParams({ q: filter.value }));
		if (!answer.ok) {
			throw new Error(answer.statusText);
		}
		const html = await answer.text();
		if (mine === asked) {
			draw(html);
		}
	} catch {
		lost();
		return;
	}
	if (mine === asked) {
		timer = setTimeout(refresh, every);
	}
	readOn();
}

// readOn asks for the letters that the page does not show yet, and puts them
// under the others. Those stay as they are, with what is selected in them.
async function readOn() {
	const whose = reading;
	if (!whose || whose.asking) {
		return;
	}
	whose.asking = true;
	const post = byId("post");
	const after = post.lastElementChild?.dataset.number ?? 0;
	try {
		const answer = await fetch("letters?" + new URLSearchParams({ id: whose.id, role: whose.role, after }));
		if (whose !== reading) {
			return;
		}
		if (!answer.ok) {
			const why = await answer.text();
			close();
			if (byId("said").hidden) { // else it says how the voyage went
				say(why, true);
			}
			return;
		}
		const html = await answer.text();
		if (whose !== reading) {
			return;
		}
		post.insertAdjacentHTML("beforeend", html);
		byId("none").hidden = post.childElementCount > 0;
		if (after === 0 && post.lastElementChild) {
			show(post.lastElementChild);
		}
	} catch {
		lost();
	} finally {
		whose.asking = false;
	}
}

// show scrolls to the start of a letter. Beside the tree the letters scroll by
// themselves, and the tree stays where it is.
function show(letter) {
	const panel = byId("letters");
	if (panel.scrollHeight > panel.clientHeight) {
		panel.scrollTop = letter.offsetTop - panel.querySelector(".top").offsetHeight;
	} else {
		letter.scrollIntoView();
	}
}

// read shows the letters of the selected voyage, or of the selected agent.
function read() {
	const line = current();
	const voyage = voyageLine();
	if (!voyage) {
		if (line) {
			say("The governor's letters stand with the voyages they are about.");
		}
		return;
	}
	const { role } = spot(line);
	const name = voyage.querySelector(".name").textContent;
	reading = { id: voyage.dataset.id, role };
	byId("whose").textContent = role ? `Letters to and from the ${role} of ${name}` : `Letters of ${name}`;
	byId("post").replaceChildren();
	byId("none").hidden = true;
	byId("letters").hidden = false;
	document.body.classList.add("reading");
	byId("letters").focus({ preventScroll: true }); // Space and Page Down scroll it
	readOn();
}

function close() {
	reading = null;
	byId("letters").hidden = true;
	document.body.classList.remove("reading");
	current()?.scrollIntoView({ block: "nearest" });
}

// move goes to the next line up or down: among a voyage's agents it stays
// among them, and elsewhere it passes over them.
function move(dir) {
	const all = lines();
	const from = all.indexOf(current());
	if (from >= 0 && !outer(all[from])) {
		const next = all[from + dir];
		if (next && !outer(next)) {
			select(next);
		}
		return;
	}
	for (let i = from + dir; i >= 0 && i < all.length; i += dir) {
		if (outer(all[i])) {
			select(all[i]);
			return;
		}
	}
}

function into() {
	const line = current();
	if (line && spot(line).kind === "voyage") {
		const agent = line.parentElement.querySelector(".agent .line");
		if (agent) {
			select(agent);
		}
	}
}

function out() {
	const line = current();
	if (line && !outer(line)) {
		select(line.closest("article").querySelector(".voyage"));
	}
}

// voyageLine is the line of the selected voyage, also from one of its agents'.
function voyageLine() {
	return current()?.closest("article")?.querySelector(".voyage");
}

// showSteps shows the buttons for what can be done with the selected voyage, as
// the server says it.
function showSteps() {
	const voyage = voyageLine();
	const can = (voyage?.dataset.steps ?? "").split(" ");
	byId("of").textContent = voyage?.querySelector(".name").textContent ?? "";
	for (const button of byId("steps").querySelectorAll("button")) {
		const step = button.dataset.step;
		button.disabled = busy;
		button.hidden = !(step === "new" || (step === "letters" && voyage) || can.includes(step) || (step === "copy" && path() !== ""));
	}
}

// path is the folder of the selected line: the voyage's worktree, and on the
// governor's line the main checkout. "" is none.
function path() {
	return voyageLine()?.dataset.path ?? current()?.closest(".governor")?.dataset.path ?? "";
}

function say(text, failed = false) {
	byId("said").textContent = text;
	byId("said").classList.toggle("failed", failed);
	byId("said").hidden = text === "";
}

function ask(open) {
	question = open;
	byId("ask").hidden = !open;
	byId("steps").hidden = Boolean(open);
	byId("question").textContent = open?.text ?? "";
}

// copy puts the text on the clipboard, which a browser may refuse.
async function copy(text) {
	try {
		await navigator.clipboard.writeText(text);
		say("Copied " + text);
	} catch {
		say("The browser does not let the page copy: " + text, true);
	}
}

function copyPath() {
	const folder = path();
	if (folder !== "") {
		copy(folder);
	} else if (voyageLine()) {
		say("This voyage is archived, and its worktree is removed: r brings it back.", true);
	}
}

const doing = { resume: "Resuming…", pause: "Pausing…", archive: "Archiving…", forget: "Forgetting…", delete: "Deleting…", new: "Starting a voyage…" };

// take asks the server to take a step with a voyage. The server answers with
// a question first, where there is one, and the yes sends that back.
// Nothing is done while the bar that says all this is out of sight.
async function take(step, id, yes = "") {
	if (busy || gone || !inSight(byId("bar"))) {
		return;
	}
	busy = true;
	say(step === "new" || yes || step === "resume" ? doing[step] : "");
	showSteps();
	let answer;
	try {
		const response = await fetch("do", { method: "POST", body: new URLSearchParams({ step, id, yes }) });
		if (!response.ok) {
			throw new Error(response.statusText);
		}
		answer = await response.json();
	} catch {
		lost();
		return;
	}
	busy = false;
	say([answer.said, answer.error].filter(Boolean).join("\n"), Boolean(answer.error));
	if (answer.ask) {
		if (answer.changed) {
			say("This has changed since you were asked, and nothing is done yet.", true);
		}
		ask({ step, id, text: answer.ask });
	}
	if (answer.created) {
		// A voyage just started is selected, and not hidden by the filter or by the
		// letters of another.
		if (reading) {
			close();
		}
		at = { kind: "voyage", id: answer.created, role: "" };
		filter.value = "";
	}
	showSteps();
	refresh();
}

function step(name) {
	if (name === "letters") {
		read();
	} else if (name === "copy") {
		copyPath();
	} else if (name === "new") {
		take("new", "");
	} else if (voyageLine()) {
		take(name, voyageLine().dataset.id);
	}
}

function reply(yes) {
	const { step, id, text } = question;
	const seen = inSight(byId("question"));
	ask(null);
	say("");
	if (yes && seen) {
		take(step, id, text);
	}
}

// escape takes away how the last action went, then the letters, and then the
// filter.
function escape() {
	if (!byId("said").hidden && !busy) {
		say("");
	} else if (reading) {
		close();
	} else if (filter.value) {
		setFilter("");
	}
}

// lost says that the server does not answer, for good.
function lost() {
	gone = true;
	document.body.classList.add("gone");
	byId("gone").hidden = false;
}

function setFilter(text) {
	filter.value = text;
	refresh();
}

const keys = {
	ArrowUp: () => move(-1),
	k: () => move(-1),
	ArrowDown: () => move(1),
	j: () => move(1),
	ArrowRight: into,
	l: into,
	ArrowLeft: out,
	h: out,
	"/": () => filter.focus(),
	Enter: () => current()?.dataset.kind === "fold" ? current().click() : read(),
	Escape: escape,
	n: () => step("new"),
	c: () => step("copy"),
	r: () => step("resume"),
	p: () => step("pause"),
	a: () => step("archive"),
	f: () => step("forget"),
	d: () => step("delete"),
};

// These move in the tree. In the letters they do not, or the selection would go
// to another voyage than the one being read, and the next key act on that.
const moves = ["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "k", "j", "h", "l", "Enter"];

// scrollLetters scrolls the letters by some lines, or in a narrow window the
// page, which they then are.
function scrollLetters(lines) {
	const panel = byId("letters");
	const by = lines * 30;
	(panel.scrollHeight > panel.clientHeight ? panel : window).scrollBy(0, by);
}

document.addEventListener("keydown", (event) => {
	// What goes with these is the browser's, as Cmd+R and Cmd+C are.
	if (gone || event.metaKey || event.ctrlKey || event.altKey) {
		return;
	}
	const pressed = event.key === "Enter" || event.key === " " ? event.target.closest("button, a, summary") : null;
	if (question && event.target !== filter) {
		// Only y is yes. Tab goes to the buttons, and Enter presses one.
		if (!pressed && !["Tab", "Shift", "CapsLock"].includes(event.key)) {
			event.preventDefault();
			reply(event.key === "y");
		}
		return;
	}
	if (event.target === filter) {
		// The letters are text here, and the arrows still move in the tree.
		if (event.key === "Escape") {
			setFilter("");
		}
		if (event.key === "Escape" || event.key === "Enter") {
			filter.blur();
		} else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
			keys[event.key]();
		} else {
			return;
		}
		event.preventDefault();
		return;
	}
	if (pressed || event.repeat && !event.key.startsWith("Arrow") && !"jk".includes(event.key)) {
		return;
	}
	if (byId("letters").contains(document.activeElement) && moves.includes(event.key)) {
		// The arrows are the browser's here, and scroll what has the focus.
		if (event.key === "j" || event.key === "k") {
			scrollLetters(event.key === "j" ? 2 : -2);
		}
		return;
	}
	if (moves.includes(event.key)) {
		// Enter is then for the line moved to, and not for a button.
		document.activeElement.blur();
	}
	if (Object.hasOwn(keys, event.key)) {
		event.preventDefault();
		keys[event.key]();
	}
});

document.addEventListener("click", (event) => {
	const line = event.target.closest(".line");
	if (line) {
		select(line, false);
	}
	const command = event.target.closest("[data-copy]");
	if (command) {
		copy(command.dataset.copy);
	}
	const button = event.target.closest("[data-step]");
	if (button) {
		step(button.dataset.step);
	}
	// A button that was clicked does not keep the focus, or Enter would press it
	// again. A click by the keyboard has no detail, and leaves the focus there.
	const pressed = event.target.closest("button, summary");
	if (pressed && event.detail > 0) {
		pressed.blur();
		if (reading && !pressed.closest("#tree")) {
			byId("letters").focus({ preventScroll: true });
		}
	}
});

document.addEventListener("dblclick", (event) => {
	const line = event.target.closest(".line");
	if (line && line.dataset.kind !== "fold") {
		read();
	}
});

byId("close").addEventListener("click", close);
byId("yes").addEventListener("click", () => reply(true));
byId("no").addEventListener("click", () => reply(false));

// toggle does not bubble.
tree.addEventListener("toggle", (event) => {
	if (event.target.id === "fold") {
		unfolded = event.target.open;
	}
}, true);

filter.addEventListener("input", refresh);
document.addEventListener("visibilitychange", refresh);
refresh();
