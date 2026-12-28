// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  // Firefox accepte uniquement un chemin relatif à son dossier de téléchargement.
  function sousDossierRelatif(chemin) {
    if (typeof chemin !== "string") throw new Error("Sous-dossier invalide.");
    const brut = chemin.trim();
    if (brut.length === 0 || brut.length > 200) throw new Error("Sous-dossier invalide.");
    if (brut.includes("\\") || brut.startsWith("/")) throw new Error("Chemin absolu refusé.");
    const segments = brut.split("/");
    for (const s of segments) {
      if (s === "" || s === "." || s === ".." || !/^[A-Za-z0-9][A-Za-z0-9._ -]*$/.test(s))
        throw new Error("Segment de chemin invalide.");
    }
    return segments.join("/");
  }
  const api = {sousDossierRelatif};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordStorageLocal = api;
})(globalThis);
