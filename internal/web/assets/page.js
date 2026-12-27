// The page's script. The server works out what the tree shows. What is here is
// what belongs to one tab: the selected line, whether the archived voyages are
// folded, the filter's text, the keys, and asking for the tree again.
"use strict";

const every = 3000; // as often as the terminal screen
const tree = document.getElementById("tree");
const filter = document.getElementById("filter");

let shown = "";      // the tree as the server last sent it
let unfolded = false;
let at = null;       // what the selected line stands for
let index = 0;       // where that line was
let gone = false;    // the server does not answer any more
let asked = 0;       // counts the requests, to drop an answer that is overtaken
let timer;

// spot is what a line stands for, also after the tree has changed.
function spot(line) {
	const { kind, id, role } = line.dataset;
	return { kind, id: id ?? line.parentElement.dataset.id ?? "", role: role ?? "" };
}

const same = (a, b) => a.kind === b.kind && a.id === b.id && a.role === b.role;

// lines are the lines that can be seen, from the top.
function lines() {
	return [...tree.querySelectorAll(".line")].filter((line) => line.checkVisibility());
}

// outer says whether up and down stop on the line from outside a voyage. The
// governor's line has no voyage.
const outer = (line) => spot(line).kind !== "agent" || spot(line).id === "";

const current = () => tree.querySelector(".line.selected");

function select(line, scroll = true) {
	current()?.classList.remove("selected");
	if (!line) {
		return;
	}
	line.classList.add("selected");
	at = spot(line);
	index = lines().indexOf(line);
	if (scroll) {
		line.scrollIntoView({ block: "nearest" });
	}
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
	const fold = document.getElementById("fold");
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
		gone = true;
		document.body.classList.add("gone");
		document.getElementById("gone").hidden = false;
		return;
	}
	if (mine === asked) {
		timer = setTimeout(refresh, every);
	}
}

// step moves to the next line up or down: among a voyage's agents it stays
// among them, and elsewhere it passes over them.
function step(dir) {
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

function setFilter(text) {
	filter.value = text;
	refresh();
}

const keys = {
	ArrowUp: () => step(-1),
	k: () => step(-1),
	ArrowDown: () => step(1),
	j: () => step(1),
	ArrowRight: into,
	l: into,
	ArrowLeft: out,
	h: out,
	"/": () => filter.focus(),
	Enter: () => current()?.dataset.kind === "fold" && current().click(),
	Escape: () => filter.value && setFilter(""),
};

document.addEventListener("keydown", (event) => {
	// What goes with these is the browser's, as Cmd+R and Cmd+C are.
	if (gone || event.metaKey || event.ctrlKey || event.altKey) {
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
	// Enter on a button or a link presses that.
	if (event.key === "Enter" && event.target.closest("button, a")) {
		return;
	}
	if (Object.hasOwn(keys, event.key)) {
		event.preventDefault();
		keys[event.key]();
	}
});

document.addEventListener("click", async (event) => {
	const line = event.target.closest(".line");
	if (line) {
		select(line, false);
	}
	const copy = event.target.closest("[data-copy]");
	if (copy) {
		await navigator.clipboard.writeText(copy.dataset.copy);
		copy.textContent = "Copied";
	}
});

// toggle does not bubble.
tree.addEventListener("toggle", (event) => {
	if (event.target.id === "fold") {
		unfolded = event.target.open;
	}
}, true);

filter.addEventListener("input", refresh);
document.addEventListener("visibilitychange", refresh);
refresh();
