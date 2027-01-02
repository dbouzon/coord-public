// Copyright © 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
"use strict";
let sessionToken = "", state = null, selected = "home", network = null, sessionGeneration = 0, apiCatalogue = null;
let missionAMeta = null, missionATexte = "", missionAJob = null;
const el = id => document.getElementById(id);
function message(text) { el("message").textContent = text; }
function node(tag, text, cls) {
  const n = document.createElement(tag);
  if (text !== undefined) n.textContent = text;
  if (cls) n.className = cls;
  return n;
}
function button(label, fn, cls) {
  const b = node("button", label, cls);
  b.type = "button";
  b.addEventListener("click", fn);
  return b;
}
async function api(path, method = "GET", body = undefined) {
  const response = await fetch(path, {
    method, headers: { "X-Coord-Manager-Token": sessionToken, ...(body === undefined ? {} : { "Content-Type": "application/json" }) },
    body: body === undefined ? undefined : JSON.stringify(body),
    cache: "no-store", credentials: "same-origin", redirect: "error"
  });
  if (!response.ok) throw new Error("Requête refusée ou indisponible (" + response.status + ").");
  return response.json();
}
function closeMenu() {
  el("sidebar").classList.remove("open");
  el("menu").setAttribute("aria-expanded", "false");
}
function navigate(id) {
  selected = id;
  closeMenu();
  message("");
  render();
  if (id === "module:openapi") loadAPICatalogue();
  if (id === "module:missiona") loadMissionA();
}
function loadAPICatalogue() {
  perform(async generation => {
    const data = await api("/api/openapi/catalogue");
    if (generation !== sessionGeneration) return;
    apiCatalogue = data;
    if (selected === "module:openapi") render();
  });
}
function loadMissionA() {
  perform(async generation => {
    const data = await api("/api/missions/missiona");
    if (generation !== sessionGeneration) return;
    missionAMeta = data;
    if (!missionATexte) missionATexte = JSON.stringify(data.configuration, null, 2);
    if (selected === "module:missiona") render();
  });
}
function renderMissionA(root) {
  heading(root, "Mission", "COORD Mission A", "Dialogue Rail à trois et synthèse LLM pour le pilote.");
  const c = card(root, "Configuration");
  if (!missionAMeta) {
    c.append(button("Charger la configuration", loadMissionA, "primary"));
    return;
  }
  row(c, "Version", missionAMeta.definition.version);
  row(c, "Exécution", missionAMeta.execution_disponible ? "Disponible" : "Non configurée sur le serveur");
  c.append(node("p", "Renseigner le thème et les trois modèles. Aucun secret dans la configuration.", "sub"));
  const label = node("label", "Configuration JSON");
  const input = node("textarea");
  input.rows = 20;
  input.value = missionATexte;
  input.addEventListener("input", () => { missionATexte = input.value; });
  label.append(input); c.append(label);
  const start = button("Lancer le banc réel", () => perform(async generation => {
    let config;
    try { config = JSON.parse(missionATexte); }
    catch (_) { throw new Error("Configuration JSON invalide."); }
    if (!window.confirm("Lancer Mission A sur les API réelles avec cette configuration ?")) return;
    start.disabled = true;
    try {
      const job = await api("/api/missions/missiona", "POST", config);
      if (generation !== sessionGeneration) return;
      missionAJob = job;
      message("Mission A lancée : " + job.id);
      if (selected === "module:missiona") render();
    } finally { start.disabled = !missionAMeta.execution_disponible; }
  }), "primary");
  start.disabled = !missionAMeta.execution_disponible;
  c.append(start);
  if (missionAJob) {
    const j = card(root, "Dernière exécution");
    row(j, "Identifiant", missionAJob.id);
    row(j, "État", missionAJob.etat);
    j.append(button("Actualiser le résultat", () => perform(async generation => {
      const data = await api("/api/missions/missiona/" + encodeURIComponent(missionAJob.id));
      if (generation !== sessionGeneration) return;
      missionAJob = data;
      if (selected === "module:missiona") render();
    }), "primary"));
    if (missionAJob.synthese) j.append(node("pre", missionAJob.synthese));
  }
}
function group(nav, label) { nav.append(node("div", label, "group")); }
function navItem(nav, id, label) {
  const b = button(label, () => navigate(id), "nav" + (selected === id ? " active" : ""));
  if (selected === id) b.setAttribute("aria-current", "page");
  nav.append(b);
}
function heading(root, label, title, description) {
  root.append(node("div", label, "eyebrow"), node("h1", title), node("p", description, "sub"));
}
function card(root, title) {
  const c = node("section", undefined, "card");
  if (title) c.append(node("h2", title));
  root.append(c);
  return c;
}
function row(c, label, value) {
  const r = node("div", undefined, "kv");
  r.append(node("span", label), node("span", value));
  c.append(r);
}
function inventory(id) { return (state.inventory || []).find(x => x.id === id); }
async function refresh() {
  const generation = sessionGeneration;
  const data = await api("/api/state");
  if (generation !== sessionGeneration) return false;
  state = data;
  render();
  return true;
}
async function perform(fn) {
  const generation = sessionGeneration;
  try { await fn(generation); }
  catch (error) { if (generation === sessionGeneration) message(error.message); }
}
function logout() {
  sessionGeneration++;
  sessionToken = ""; state = null; network = null; apiCatalogue = null; selected = "home";
  missionAMeta = null; missionATexte = ""; missionAJob = null;
  message("Session fermée."); render();
}
function render() {
  const nav = el("navigation"), root = el("dashboard");
  nav.replaceChildren(); root.replaceChildren();
  group(nav, "Console");
  navItem(nav, "home", "Vue générale");
  if (!state) {
    el("login-panel").hidden = false; root.hidden = true;
    el("session-state").textContent = "Session fermée";
    el("session-state").className = "badge";
    el("crumb").textContent = "Manager / Session";
    return;
  }
  el("login-panel").hidden = true; root.hidden = false;
  el("session-state").textContent = "Session ouverte";
  el("session-state").className = "badge on";
  group(nav, "Modules");
  for (const m of state.catalog) navItem(nav, "module:" + m.id, m.name);
  if (!state.catalog.some(m => m.id === "mission")) {
    navItem(nav, "mission-pending", "COORD Mission");
  }
  group(nav, "Administration");
  navItem(nav, "linear-connection", "Connexion Linear");
  navItem(nav, "network", "Réseau TCP");
  navItem(nav, "session", "Session");
  const m = state.catalog.find(x => "module:" + x.id === selected);
  el("crumb").textContent = "Manager / " + (m ? m.name : selected === "mission-pending" ? "COORD Mission" : selected === "linear-connection" ? "Connexion Linear" : selected === "network" ? "Réseau TCP" : selected === "session" ? "Session" : "Vue générale");
  if (selected === "home") {
    heading(root, "Administration", "Vue générale", "Catalogue des composants et inventaire déclaré.");
    const stats = node("div", undefined, "stats");
    for (const [label, count] of [["Composants du catalogue", state.catalog.length], ["Versions déclarées", (state.inventory || []).length]]) {
      const s = node("div", undefined, "card stat");
      s.append(node("small", label), node("b", String(count))); stats.append(s);
    }
    root.append(stats);
    const c = card(root, "Référence GitHub");
    row(c, "Dépôt", state.repository);
    row(c, "Commit main", state.remote_commit || "Non synchronisé");
    row(c, "Inventaire", state.inventory_status);
    const actions = node("div", undefined, "actions");
    const sync = button("Actualiser depuis GitHub", () => perform(async generation => {
      sync.disabled = true;
      try {
        await api("/api/sync", "POST");
        if (generation === sessionGeneration && await refresh()) message("Référence GitHub actualisée.");
      } finally { sync.disabled = false; }
    }), "primary");
    actions.append(sync); c.append(actions);
    const list = card(root, "Modules");
    for (const x of state.catalog) list.append(button(x.name + " →", () => navigate("module:" + x.id), "navlink"));
  } else if (m && m.id === "missiona") {
    renderMissionA(root);
  } else if (m && m.id === "openapi") {
    heading(root, "Module", m.name, "Catalogue des API et tarifs publics documentés.");
    const c = card(root, "Catalogue");
    c.append(button("Relire le catalogue local", loadAPICatalogue, "primary"));
    if (!apiCatalogue) {
      c.append(node("p", "Catalogue non chargé. Vérifier le chemin -api-catalogue au démarrage.", "sub"));
    } else {
      row(c, "Version", apiCatalogue.version || "Inconnue");
      row(c, "Mise à jour", apiCatalogue.mise_a_jour_utc || "Inconnue");
      c.append(node("p", "Prix publics indicatifs en USD par million de jetons. Aucun appel fournisseur n’est effectué.", "sub"));
      for (const a of apiCatalogue.apis) {
        const d = node("details", undefined, "card");
        d.append(node("summary", a.nom));
        row(d, "Identifiant", a.cle);
        row(d, "Type", a.type || "Inconnu");
        row(d, "Modèle", a.modele_reference || "Inconnu");
        row(d, "Adresse", a.endpoint_base || "Inconnue");
        row(d, "Protocole", a.protocole || "Inconnu");
        const prices = a.tarifs_publics || {};
        const price = v => typeof v === "number" ? String(v) : "Inconnu";
        row(d, "Entrée", price(prices.entree_usd_par_million_jetons));
        row(d, "Sortie", price(prices.sortie_usd_par_million_jetons));
        row(d, "Source tarif", a.source_tarif || "Inconnue");
        c.append(d);
      }
    }
  } else if (m) {
    heading(root, "Module", m.name, "Fiche du catalogue et version déclarée.");
    const c = card(root, "Informations");
    row(c, "Type", m.kind); row(c, "Source", m.path);
    const local = inventory(m.id);
    row(c, "Version déclarée", local ? local.version : "Non renseignée");
    row(c, "Commit déclaré", local ? local.commit : "Non renseigné");
    row(c, "Installation", m.installable ? "Disponible selon le catalogue" : "Non disponible");
    card(root, "Configuration").append(node("p", "Les paramètres modifiables de ce module ne sont pas encore exposés par le serveur.", "sub"));
  } else if (selected === "mission-pending") {
    heading(root, "Module", "COORD Mission", "Gestion des missions et de leurs transitions.");
    const c = card(root, "Connexion au serveur");
    row(c, "État", "Non exposé par le catalogue Manager");
    c.append(node("p", "La connexion et les paramètres seront disponibles lorsque COORD Mission sera déclaré par le serveur Manager.", "sub"));
  } else if (selected === "linear-connection") {
    renderLinearConnection(root);
  } else if (selected === "network") {
    heading(root, "Administration", "Réseau TCP", "Contrôle ponctuel des ports IPv4 sur 127.0.0.1.");
    const c = card(root, "Ports loopback");
    c.append(node("p", "Une disponibilité observée ne constitue pas une réservation.", "sub"));
    const check = button("Vérifier les ports TCP", () => perform(async generation => {
      check.disabled = true;
      try {
        const ports = await api("/api/network");
        if (generation !== sessionGeneration) return;
        network = ports;
        if (selected === "network") render();
      } finally { check.disabled = false; }
    }), "primary");
    c.append(check);
    if (network) {
      const free = network.filter(x => x.status === "libre instantanement").length;
      const busy = network.filter(x => x.status === "occupe").length;
      c.append(node("p", free + " libres, " + busy + " occupés, " + (network.length-free-busy) + " inconnus."));
      const details = node("details");
      details.append(node("summary", "Détail des ports"), node("p", network.map(x => x.port + " : " + x.status).join(" · ")));
      c.append(details);
    }
  } else if (selected === "session") {
    heading(root, "Administration", "Session", "Gestion de la session locale.");
    card(root, "Accès").append(button("Fermer la session", logout));
  }
}
el("login").addEventListener("submit", event => {
  event.preventDefault();
  sessionToken = el("token").value;
  const generation = ++sessionGeneration;
  perform(async () => {
    try {
      if (await refresh()) { el("token").value = ""; message("Session ouverte."); }
    } catch (error) {
      if (generation === sessionGeneration) { sessionToken = ""; state = null; render(); }
      throw error;
    }
  });
});
el("menu").addEventListener("click", () => {
  const open = el("sidebar").classList.toggle("open");
  el("menu").setAttribute("aria-expanded", String(open));
});
document.addEventListener("keydown", event => { if (event.key === "Escape") closeMenu(); });
render();


function renderLinearConnection(root) {
  heading(root, "Administration", "Connexion Linear", "Associer coord-linear à une instance de mission-linear.");
  const c = card(root, "Mission sélectionnée");
  const select = node("select");
  select.setAttribute("aria-label", "Instance mission-linear");
  c.append(select);
  const base = "/api/missions/mission-linear";
  const save = button("Enregistrer l’association", () => perform(async () => {
    if (!select.value) throw new Error("Sélectionner une instance.");
    await api(base + "/association", "POST", {
      connecteur: "coord-linear", instance_id: select.value, type: "mission-linear", version: "1.0.0"
    });
    message("Association enregistrée.");
  }), "primary");
  save.disabled = true;
  c.append(save);
  const create = card(root, "Créer une instance");
  const input = node("input");
  input.placeholder = "Identifiant de l’instance";
  input.setAttribute("aria-label", "Identifiant de l’instance");
  create.append(input, button("Créer", () => perform(async generation => {
    const id = input.value.trim();
    await api(base + "/instances", "POST", {id, type: "mission-linear", version: "1.0.0"});
    if (generation !== sessionGeneration) return;
    if (selected === "linear-connection") render();
    message("Instance créée.");
  }), "primary"));
  perform(async generation => {
    const [instances, association] = await Promise.all([api(base + "/instances"), api(base + "/association")]);
    if (generation !== sessionGeneration || selected !== "linear-connection" || !select.isConnected) return;
    const empty = node("option", "Sélectionner une instance"); empty.value = ""; select.append(empty);
    for (const i of instances) {
      const option = node("option", i.id + " · " + i.type + " " + i.version);
      option.value = i.id; select.append(option);
    }
    select.value = association.instance_id || "";
    save.disabled = !select.value;
    select.addEventListener("change", () => { save.disabled = !select.value; });
  });
}

