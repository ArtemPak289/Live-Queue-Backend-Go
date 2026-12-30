const $ = (id) => document.getElementById(id);
const node = (tag, text) => {
  let n = document.createElement(tag);
  n.textContent = text;
  return n;
};
let joining = false;
let selected,
  ticket = Number(sessionStorage.ticket) || 0,
  socket,
  people = [],
  auth = "",
  role,
  visitor = true,
  version = 0,
  deskVersion = 0;
const report = (e) => ($("error").textContent = e.message || "");
async function api(path, body, token) {
  const res = await fetch(path, {
    method: body ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw Error(data.error || "Request failed");
  return data;
}
for (let i = 0; i < 12; i++) {
  let p = document.createElementNS("http://www.w3.org/2000/svg", "path");
  p.setAttribute(
    "d",
    "M-10 " +
      (34 + i * 4) +
      " C100 " +
      (-65 + i * 9) +
      " 164 " +
      (152 - i * 5) +
      " 310 " +
      (4 + i * 4),
  );
  $("waves").append(p);
}
function connect(branch) {
  socket?.close();
  const ws = (socket = new WebSocket(
    (location.protocol === "https:" ? "wss://" : "ws://") +
      location.host +
      "/ws/branch/" +
      branch,
  ));
  ws.onopen = () => {
    if (ws === socket) $("signal").textContent = "● Live";
  };
  ws.onmessage = () => {
    if (ws === socket && visitor && !joining) refresh().catch(report);
  };
  ws.onclose = () => {
    if (socket === ws) {
      $("signal").textContent = "Polling";
      setTimeout(() => {
        if (socket === ws) connect(branch);
      }, 5000);
    }
  };
}
function show(entry) {
  const person = people.find((m) => m.id === selected);
  $("who").textContent = person?.name || "—";
  $("length").textContent =
    (entry?.service_duration_min || $("duration").value) + " min";
  $("time").textContent = entry
    ? "#" + entry.id
    : person
      ? person.estimated_wait_time_min + " min"
      : "—";
  $("kind").textContent = entry ? "YOUR TICKET" : "VISIT PREVIEW";
  $("caption").textContent = entry
    ? {
        called: "Your turn — head to your specialist",
        waiting: "Waiting · about " + entry.estimated_wait_time_min + " min",
        in_progress: "In service",
        completed: "Visit complete",
        rejected: "Ticket closed",
        no_show: "Missed call",
      }[entry.status] || entry.status
    : "Estimated wait";
  $("forget").hidden = !entry;
  $("join").hidden = !!ticket;
  $("branch").disabled = !!ticket;
  $("submit").disabled = !person || person.status === "break";
  $("people").replaceChildren();
  if (!people.length)
    $("people").textContent = "No specialists at this location.";
  for (let m of people) {
    let b = node("button", "");
    b.className = "person";
    b.disabled = m.status === "break" || !!entry;
    b.setAttribute("aria-pressed", m.id === selected);
    b.append(
      node(
        "b",
        m.name
          .split(" ")
          .map((w) => w[0])
          .join("")
          .slice(0, 2),
      ),
      document.createTextNode(m.name),
      node(
        "span",
        m.status === "break" ? "On break" : m.estimated_wait_time_min + " min",
      ),
    );
    b.onclick = () => {
      selected = m.id;
      show();
    };
    $("people").append(b);
  }
}
let branches = [];
async function refresh() {
  const v = ++version;
  let e = ticket ? await api("/queue/status/" + ticket) : null;
  if (v !== version) return;
  if (e && Number($("branch").value) !== e.branch_id) {
    $("branch").value = e.branch_id;
    connect(e.branch_id);
  }
  let id = Number($("branch").value),
    branch = branches.find((b) => b.id === id);
  if (!branch) throw Error("No branches available yet.");
  let data = await api("/branches/" + id + "/masters");
  if (v !== version) return;
  $("address").textContent = branch.address + " · " + branch.working_hours;
  people = data;
  if (e) selected = e.master_id;
  else if (!people.some((m) => m.id === selected && m.status !== "break"))
    selected = people.find((m) => m.status !== "break")?.id;
  show(e);
}
$("duration").onchange = () => show();
$("branch").onchange = () => {
  selected = null;
  people = [];
  show();
  connect($("branch").value);
  refresh().catch(report);
};
$("forget").onclick = () => {
  ticket = 0;
  sessionStorage.removeItem("ticket");
  refresh().catch(report);
};
async function track(id) {
  const t = await api("/queue/status/" + id);
  ticket = t.id;
  sessionStorage.ticket = ticket;
  await refresh();
}
$("track").onsubmit = (e) => {
  e.preventDefault();
  report({});
  track($("number").value).catch(report);
};
$("join").onsubmit = async (e) => {
  e.preventDefault();
  if (joining || ticket) return;
  joining = true;
  ++version;
  $("branch").disabled = true;
  report({});
  $("submit").disabled = true;
  try {
    let data = Object.fromEntries(new FormData(e.target));
    let r = await api("/queue/join", {
      ...data,
      branch_id: +$("branch").value,
      master_id: selected,
      service_duration_min: +data.service_duration_min,
    });
    ticket = r.queue_entry.id;
    sessionStorage.ticket = ticket;
    e.target.reset();
    $("join").hidden = true;
    await refresh();
  } catch (e) {
    report(e);
    $("submit").disabled = false;
    $("branch").disabled = !!ticket;
  } finally {
    joining = false;
  }
};
document.querySelectorAll("nav button").forEach(
  (b) =>
    (b.onclick = () => {
      visitor = b.dataset.tab === "visit";
      report({});
      $("staff").hidden = visitor;
      $("visit").hidden = !visitor;
      for (const btn of b.parentNode.children)
        btn.setAttribute("aria-pressed", b === btn);
      if (!visitor && auth) loadDesk().catch(report);
      if (visitor) refresh().catch(report);
    }),
);
async function loadDesk() {
  let v = ++deskVersion;
  let admin = role === "admin",
    rows = await api(
      admin ? "/admin/stats/daily" : "/master/queue",
      null,
      auth,
    );
  let stats = admin ? await api("/admin/stats/retention", null, auth) : null;
  if (v !== deskVersion || !auth) return;
  $("login").hidden = true;
  $("desk").hidden = false;
  $("title").textContent = admin
    ? "Today (UTC) · " + stats.retention_rate_pct + "% returning overall"
    : "Active tickets · " + rows.length;
  $("list").replaceChildren();
  if (!rows.length) $("list").textContent = "Nothing in the queue.";
  for (let r of rows) {
    let item = node("div", "");
    item.className = "task";
    $("list").append(item);
    if (admin) {
      item.append(
        node("strong", r.branch_name),
        node("div", r.clients + " clients · " + r.total_amount.toFixed(2)),
      );
      continue;
    }
    item.append(
      node("strong", "#" + r.id + " · " + r.client_name),
      node("div", r.status.replace("_", " ")),
    );
    let amount = node("input", ""),
      method = node("select", "");
    if (r.status === "in_progress") {
      amount.type = "number";
      amount.min = ".01";
      amount.step = ".01";
      amount.required = true;
      amount.placeholder = "Amount";
      amount.ariaLabel = "Amount";
      method.ariaLabel = "Method";
      method.append(new Option("Card", "card"), new Option("Cash", "cash"));
      item.append(amount, method);
    }
    for (let action of {
      waiting: ["call", "reject"],
      called: ["start", "reject"],
      in_progress: ["complete"],
    }[r.status] || []) {
      let b = node(
        "button",
        action === "reject" && !r.swapped_count
          ? "Skip / reject"
          : action[0].toUpperCase() + action.slice(1),
      );
      b.onclick = async () => {
        if (action === "complete" && !amount.reportValidity()) return;
        if (
          action === "reject" &&
          !confirm(
            "Move this ticket back one place, or close it if no swap is possible?",
          )
        )
          return;
        b.disabled = true;
        report({});
        try {
          await api(
            "/queue/" + r.id + "/" + action,
            action === "complete"
              ? { amount: +amount.value, method: method.value }
              : {},
            auth,
          );
          await loadDesk();
        } catch (e) {
          report(e);
          b.disabled = false;
        }
      };
      item.append(b);
    }
  }
}
$("login").onsubmit = (e) => {
  e.preventDefault();
  report({});
  auth = $("token").value.trim();
  role = $("role").value;
  loadDesk()
    .then(() => ($("token").value = ""))
    .catch((e) => {
      auth = "";
      report(e);
    });
};
$("out").onclick = () => {
  auth = "";
  $("desk").hidden = true;
  $("list").replaceChildren();
  $("login").hidden = false;
};
api("/branches")
  .then((data) => {
    branches = data;
    data.forEach((b) => $("branch").add(new Option(b.name, b.id)));
    if (data.length) connect($("branch").value);
    return refresh();
  })
  .catch((e) => {
    if (ticket) {
      $("forget").hidden = false;
    }
    report(e);
  });
setInterval(() => {
  if (document.hidden) return;
  if (visitor && !joining && branches.length) refresh().catch(report);
  else if (
    !visitor &&
    auth &&
    !$("list").contains(document.activeElement) &&
    !$("list").querySelector("input")
  )
    loadDesk().catch(report);
}, 15000);
