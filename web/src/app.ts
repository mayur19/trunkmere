// Thin client for the query API. Each view calls one endpoint and renders
// the JSON. The endpoints answer 501 until their tasks land (TM-322,
// TM-326, TM-327); the page shows which task is missing.

type View = "log" | "blame" | "diff";

interface ApiError {
  error: string;
  task?: string;
}

const endpoint: Record<View, string> = {
  log: "/api/log",
  blame: "/api/blame",
  diff: "/api/diff",
};

let view: View = "log";

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  return e;
}

function showFields(): void {
  for (const label of document.querySelectorAll<HTMLElement>("form label")) {
    const cls = label.className;
    label.hidden = cls !== "" && !cls.split(" ").includes("for-" + view);
  }
}

function render(target: HTMLElement, data: unknown): void {
  target.replaceChildren();
  if (Array.isArray(data)) {
    const table = el("table");
    for (const row of data) {
      const tr = el("tr");
      for (const v of Object.values(row as Record<string, unknown>)) tr.append(el("td", String(v)));
      table.append(tr);
    }
    target.append(table);
    return;
  }
  target.append(el("pre", JSON.stringify(data, null, 2)));
}

async function run(form: HTMLFormElement): Promise<void> {
  const out = document.getElementById("result") as HTMLElement;
  const params = new URLSearchParams();
  for (const [k, v] of new FormData(form)) if (typeof v === "string" && v !== "") params.set(k, v);
  try {
    const res = await fetch(`${endpoint[view]}?${params}`);
    const body = (await res.json()) as unknown;
    if (!res.ok) {
      const err = body as ApiError;
      out.replaceChildren(el("p", `${err.error}${err.task ? ` — see ${err.task} in docs/TASKS.md` : ""}`));
      out.firstElementChild?.classList.add("notice");
      return;
    }
    render(out, body);
  } catch (e) {
    out.replaceChildren(el("p", `Request failed: ${String(e)}`));
  }
}

async function health(): Promise<void> {
  const s = document.getElementById("health") as HTMLElement;
  try {
    const res = await fetch("/api/health");
    s.textContent = res.ok ? "server up" : `server answered ${res.status}`;
  } catch {
    s.textContent = "server unreachable";
  }
}

for (const b of document.querySelectorAll<HTMLButtonElement>("nav button")) {
  b.addEventListener("click", () => {
    view = b.dataset.view as View;
    for (const o of document.querySelectorAll("nav button")) o.setAttribute("aria-pressed", String(o === b));
    showFields();
  });
}
const form = document.getElementById("query") as HTMLFormElement;
form.addEventListener("submit", (ev) => {
  ev.preventDefault();
  void run(form);
});
showFields();
void health();
