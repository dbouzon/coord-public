# Rapport de mission M-COORD-I18N-01 — Routes linguistiques serveur

- **Mission** : M-COORD-I18N-01 (issue #60)
- **Pilote** : Denis Bouzon
- **Réalisation** : Mistral/Vibe via connecteur MCP (compte vibemcp)
- **Critique du plan** : Gemini (rail llmbridge, contrat coord.llm.v1) — plan v2 VERDICT PLAN_ACCEPTE, consigné dans l'issue #60 (commentaire 7515957515)
- **Date** : 2026-12-08
- **Branche** : mission/coord-i18n-01 (depuis main 84d667b)

## Objet

25 URL servies en rendu serveur : 5 pages marketing (/, /presentation, /engine, /tarifs, /apropos) x 5 langues (fr, en, de, es, zh), avec hreflang, canonicals, cache explicite et sitemap multilingue.

## Réalisation

- `go/cmd/coord-front/i18n.go` (nouveau) : routeur `estCheminLangue` branché dans `servirFront` avant le routage SPA et le FileServer ; rendu serveur des pages traduites à partir des tables existantes `front/js/langues/*.js` (analyseur dédié : retrait des commentaires hors chaînes, virgules finales tolérées, décodage strict, repli français fail-fermé).
- `go/cmd/coord-front/seo.go` : insertion du seul aiguillage (4 lignes + commentaire).
- `front/sitemap.xml` : 25 blocs URL, alternates hreflang identiques au head HTML et à l'en-tête HTTP Link (triple cohérence), x-default vers l'URL française.
- `go/cmd/coord-front/i18n_test.go` (nouveau) : 8 tests (parsing des 5 tables réelles, table de cas du routeur, 301 slash final, 301 /fr vers URL nue, 20 pages servies avec canonical auto-référent + alternates + en-tête Link + Cache-Control par page + jamais de Vary: Accept-Language, contenu tarifs traduit avec grille et date RFC 3339, cohérence sitemap 25 URL).

## Invariants du plan v2 respectés

1. Canonical AUTO-RÉFÉRENT sur chaque URL servie (la divergence « /fr servi aussi » du plan v1 est résolue par la 301 : canonical français unique aux URL nues).
2. Liens de langues crawlables (vrais `<a href hreflang>`), pas de bascule JavaScript côté serveur.
3. Cache-Control explicite (3600 s pour /tarifs, 86400 s sinon), jamais de Vary: Accept-Language.
4. hreflang en triple cohérence : head HTML = en-tête HTTP Link = sitemap.
5. URL sans slash final, 301 unique depuis la variante avec slash.

## Dettes et écarts documentés

- **Duplication temporaire du calcul des lignes tarifs** dans `pageTarifsLangue` (copie fidèle de `pageTarifs`, tarifs.go inchangé) : extraction commune à prévoir dans une mission ultérieure. Idem pour la boucle catalogue de `pageEngineLangue` (copie de `pageEngine`).
- **Libellés engine** (`libellesEngine`) : seules chaînes nouvelles de la mission (titres, en-têtes de colonnes, métiers, états), traduites dans les 5 langues, absents des tables i18n existantes.
- **404 explicite** pour les URL /xx/<route-SPA> hors périmètre SEO (ex. /en/creation) : aucune promesse de référencement, comportement documenté dans le code et les tests.
- **Latence /tarifs** : à mesurer en recette (résidu non bloquant de la critique Gemini).

## Vérifications

- `go vet` propre, build OK, gofmt OK (fichiers de la mission).
- Suite complète `go test ./cmd/coord-front/` : OK (tests existants inchangés et verts).

## Reste à faire (pilote uniquement)

Réception indépendante au SHA exact (Gemini via llmbridge), fusion de la PR, clôture de l'issue #60, déploiement coord-deploy, activation, re-soumission GSC.
