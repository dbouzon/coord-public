COORD — Spécification du parcours de cadrage et de rédaction

**Version :** 1.1 — 30 novembre 2026
**Statut :** spécification figée (docs/), issue M-COORD-SPEC-PARCOURS-01 ; v1.1 en revue
**Périmètre :** parcours utilisateur d'une mission, du premier échange pilote–directeur jusqu'au livrable produit par le rédacteur.

## Journal des versions

- **v0.1 (30/11/2026) :** version initiale.
- **v0.2 (30/11/2026) :** règles de dialogue du rédacteur ajoutées ; définition du changement substantiel ; verrou de production pendant le re-cadrage ; faisabilité ré-évaluable en cours de cadrage ; issue d'échec de la réception ; sorties de blocage explicites ; correspondance parcours/états ; glossaire validation/réception ; multi-missions ; exemple de cas limite en production.
- **v1.0 (30/11/2026) :** intégration de la critique OpenAI (session pont coord-spec-parcours-01, verdict SPEC_VALIDABLE) : détaillage du comportement de l'interface en cas d'erreur (§8.3, point majeur) ; explicitation des déclencheurs de la ré-évaluation de la faisabilité (§3, point mineur) ; identification visuelle des rôles dans les chats par préfixe et code couleur (§8.4, décision pilote).
- **v1.1 (30/11/2026) :** intégration des ajouts pilote sur la création de mission (§7) : choix initial du type Chat / Codage / Document fixé à la création, suppression du champ « Intention », masquage des sources pour le type Chat, sources compatibles et obligatoires seulement si nécessaire pour Codage et Document, changement de type = nouvelle mission ; niveaux Essai / Analyse / Excellent affichés à titre informatif sans connexion technique dans cette version ; choix des contrôleurs et rédacteurs en bloc compact avec logos (lisible sans logos) ; clôture du chat de cadrage à la validation de la mission par le pilote. Renumérotation des sections (l'ancien §7 devient §8 et suivantes) et 6 nouveaux critères de recette (19 à 24).

## 1. Objectif

COORD doit guider le pilote depuis une intention encore imprécise jusqu'à une mission définie, vérifiée, validée et transmise au rédacteur. Le travail se poursuit ensuite dans un chat de production entre le directeur et le rédacteur, jusqu'à l'obtention du livrable convenu.

Le parcours comporte deux conversations distinctes, rattachées à une même mission :

1. **Chat de cadrage : pilote ↔ directeur.** Il sert à préciser et valider la mission.
2. **Chat de production : directeur ↔ rédacteur.** Il sert à exécuter la mission et à obtenir le livrable.

Le dialogue de cadrage reste conservé comme historique. Il n'est pas copié dans l'ordre de mission transmis au rédacteur.

## 2. Rôles

- **Pilote :** exprime le besoin, répond aux questions, arbitre les choix et valide ou corrige la mission proposée. Il reste l'arbitre final de la réception du livrable.
- **Directeur :** conduit le cadrage, vérifie la faisabilité, construit les étapes, précise le livrable, présente une synthèse au pilote, rédige l'ordre de mission final et dirige le travail du rédacteur. Il est seul juge du caractère substantiel d'un changement, sous contrôle du pilote en cas de doute.
- **Rédacteur :** exécute l'ordre de mission validé et échange avec le directeur dans le chat de production. Il produit ou révise le livrable. Il peut signaler une incohérence, une information manquante ou une impossibilité de l'ordre de mission ; il ne peut pas en décider l'interprétation seul.
- **COORD :** conserve l'état de la mission, les deux conversations, les validations, les transmissions et les livrables associés.

## 3. Parcours A — Cadrage pilote–directeur

Le directeur conduit le cadrage en cinq étapes. Il pose des questions ciblées, de préférence une question à la fois. Il peut proposer des choix, mais accepte une réponse libre. Il réutilise les réponses déjà données et ne demande pas à nouveau une information acquise.

**Ordre des étapes.** Les cinq étapes sont présentées dans un ordre logique usuel, mais le cadrage n'est pas strictement linéaire : le directeur peut revenir sur une étape acquise lorsque les réponses du pilote la modifient. Toute ré-évaluation modifie la synthèse en cours, et le directeur signale au pilote ce qui a changé.

**Ré-évaluation de la faisabilité.** La faisabilité est ré-évaluée lorsque l'un des déclencheurs suivants survient : (a) le livrable attendu change ou se précise ; (b) le périmètre ou une exclusion est ajouté, retiré ou modifié ; (c) une source, un fichier, un accès ou une donnée d'entrée annoncé devient indisponible, ou une nouvelle ressource est ajoutée ; (d) une contrainte de délai, de langue ou de format apparaît ou change. La ré-évaluation est mentionnée au pilote avec sa conclusion (qualification inchangée, dégradée ou améliorée) ; elle ne réinitialise pas le cadrage acquis sur les autres étapes.

### Étape 1 — Définir l'objectif

Le directeur établit ce que le pilote cherche à obtenir et pourquoi. Il reformule l'objectif en termes concrets et vérifie que le pilote s'y reconnaît.

**Résultat attendu :** une formulation provisoire de l'objectif, confirmée ou corrigée par le pilote.

### Étape 2 — Évaluer la faisabilité

Le directeur examine si l'objectif peut être atteint dans le cadre de COORD, au regard des informations, sources, accès, compétences, contraintes et délais connus. Il distingue les faits établis, les hypothèses et les informations manquantes.

Si l'objectif n'est pas réalisable en l'état, il explique le blocage et propose des options : réduire le périmètre, obtenir une source ou un accès, modifier le résultat attendu, ou arrêter le cadrage.

**Résultat attendu :** faisabilité qualifiée (réalisable, réalisable sous conditions, ou non réalisable en l'état), avec ses motifs et conditions. Cette qualification est provisoire tant que le livrable et le périmètre ne sont pas stabilisés.

### Étape 3 — Définir les étapes de travail

Le directeur propose un enchaînement d'étapes cohérent avec l'objectif et la faisabilité. Il précise les dépendances utiles, les décisions attendues du pilote et les éventuelles sources ou entrées nécessaires.

**Résultat attendu :** un plan de travail suffisamment concret pour guider le rédacteur et permettre au pilote d'en apprécier le périmètre.

### Étape 4 — Définir le livrable

Le directeur demande au pilote quel résultat concret doit être remis. Il précise avec lui le format, le contenu attendu, le niveau de détail, la langue, les destinataires éventuels et les critères d'acceptation pertinents. Il ne choisit pas le livrable à la place du pilote ; il peut présenter des options pour l'aider.

**Résultat attendu :** un livrable décrit sans ambiguïté, avec des critères permettant de juger s'il répond à la demande.

### Étape 5 — Présenter et valider la mission

Le directeur présente une synthèse lisible comprenant au minimum :

- objectif ;
- périmètre et exclusions utiles ;
- résultat de l'évaluation de faisabilité et conditions ;
- sources, entrées et accès disponibles ou à obtenir (pour le type Chat, le dialogue de cadrage lui-même constitue l'entrée) ;
- étapes de travail ;
- contraintes et limites ;
- livrable et critères d'acceptation.

Le pilote peut corriger chaque élément. Une correction remet la mission en cadrage sur les éléments concernés ; le directeur actualise la synthèse et la représente. Tant que le pilote n'a pas explicitement validé la synthèse et que le directeur ne l'a pas jugée cohérente et exécutable, la mission reste en cadrage. Le système ne transmet pas de mission incomplète au rédacteur.

**Résultat attendu :** une mission validée par le pilote et le directeur.

**Clôture du cadrage.** L'échange avec le directeur se termine lorsque le directeur propose la mission au pilote et que celui-ci la valide. La validation clôt le chat de cadrage : le dialogue est clos et conservé en historique, sans nouveau message du directeur. Les échanges postérieurs se déroulent dans le chat de production ; en cas de changement substantiel, le cadrage est réouvert sur les éléments concernés (§5.2), la mission repasse en CADRAGE_EN_COURS, et le chat de cadrage se referme à la nouvelle validation.

## 4. Transition — Rédaction de l'ordre de mission

Après validation, le directeur transforme la synthèse en un ordre de mission autonome, rédigé au propre. Cet ordre contient les informations nécessaires à l'exécution et ne contient pas le verbatim du chat, les hésitations de cadrage ni les échanges techniques internes.

Le système conserve un lien vers l'historique de cadrage dans le dossier de mission, sans l'injecter dans le texte remis au rédacteur. Le directeur vérifie que l'ordre final correspond à la synthèse approuvée. Toute modification substantielle après validation est soumise au pilote avant transmission (voir la définition au §5.1).

L'ordre de mission comprend :

1. identifiant et titre de mission ;
2. objectif ;
3. contexte utile ;
4. périmètre et limites ;
5. sources, fichiers, URLs, accès et données d'entrée ;
6. faisabilité, hypothèses et conditions ;
7. étapes ;
8. livrable attendu ;
9. critères d'acceptation ;
10. contraintes de format, langue, sécurité ou délai, si pertinentes.

Quand la mission est complète, le directeur la transmet au rédacteur et ouvre ou active le chat de production associé. La transmission est enregistrée avec la version de l'ordre envoyé et son horodatage.

## 5. Parcours B — Production directeur–rédacteur

Dans le chat de production, le directeur et le rédacteur travaillent à partir de l'ordre de mission validé. Le directeur transmet les consignes et les éléments d'entrée utiles. Le rédacteur peut demander des précisions au directeur ; le directeur arbitre ces questions en s'appuyant sur l'ordre validé et, si nécessaire, retourne au pilote pour décision.

### 5.1 Changement substantiel

Un changement est **substantiel** s'il modifie au moins un des éléments suivants de la mission validée : l'objectif, le périmètre ou les exclusions, les étapes de travail, le livrable attendu, ou les critères d'acceptation.

Un changement est **non substantiel** s'il apporte une précision, un complément d'information ou une correction de détail qui laisse ces éléments inchangés. Le directeur apprécie la catégorie ; en cas de doute, il tranche en faveur du substantiel et le soumet au pilote. Quelques exemples indicatifs :

- substantiel : passer d'un synopsis à un manuscrit complet, changer la langue du livrable, ajouter un chapitre au périmètre ;
- non substantiel : corriger un nom propre, préciser un format de fichier, fournir un document d'entrée supplémentaire compatible avec le périmètre.

### 5.2 Suspension et verrou de production

Si une demande du pilote constitue un changement substantiel, le directeur suspend l'exécution concernée et la mission passe à l'état BLOQUEE. Pendant la suspension :

- le chat de production est en lecture seule pour le rédacteur, à l'exception d'un tour en cours que le directeur peut laisser finir s'il reste utile sur l'ancienne base ; le directeur indique explicitement ce qu'il en advient ;
- le directeur fait actualiser la mission dans le cadrage pilote–directeur (réouverture du chat de cadrage, cf. §3) et obtient une nouvelle validation avant de poursuivre ;
- l'ordre de mission mis à jour est transmis à nouveau avec une nouvelle version et un nouvel horodatage ; le rédacteur repart de cette base et non de l'ancienne.

La mission reprend à l'état EN_PRODUCTION dès que la nouvelle validation et la retransmission sont acquises.

### 5.3 Réception du livrable

Le rédacteur remet le livrable final dans l'espace de la mission. Le directeur vérifie chaque critère d'acceptation et consigne le résultat de la réception, critère par critère. Deux issues sont possibles :

- **Réception acceptée :** tous les critères sont satisfaits, ou les écarts sont mineurs et acceptés explicitement. Le pilote est informé et peut, en dernier ressort, refuser la réception ; le pilote reste l'arbitre final.
- **Réception refusée :** un ou plusieurs critères ne sont pas satisfaits. Le directeur indique au rédacteur les corrections attendues, en se référant aux critères convenus ; la mission reste en production jusqu'à une nouvelle remise. Si le désaccord persiste entre directeur et rédacteur sur l'exécution, ou si le refus remet en cause la mission elle-même, le directeur retourne au pilote pour décision (correction supplémentaire, ajustement de la mission par le cadrage, ou clôture sans réception).

La réception est consignée avec sa date, la version du livrable concernée et le détail du contrôle des critères.

## 6. États fonctionnels

| État | Signification | Action possible |
|---|---|---|
| CADRAGE_EN_COURS | Le directeur et le pilote précisent les cinq étapes. | Poursuivre le dialogue et mettre à jour les éléments de cadrage. |
| A_VALIDER | Une synthèse complète est présentée au pilote. | Corriger ou valider la synthèse. Une correction fait revenir à CADRAGE_EN_COURS sur les éléments concernés. |
| VALIDEE | Le pilote et le directeur ont validé une mission cohérente. Le chat de cadrage est clos. | Générer l'ordre de mission final. |
| PRETE_A_TRANSMETTRE | L'ordre propre est rédigé et vérifié. | Transmettre au rédacteur. |
| EN_PRODUCTION | Le chat directeur–rédacteur est actif. | Exécuter, suivre et corriger le travail. |
| A_RECEVOIR | Le rédacteur a remis un livrable final. | Vérifier les critères d'acceptation. Issues : réception acceptée (TERMINEE) ou refusée (retour à EN_PRODUCTION avec corrections attendues). |
| TERMINEE | Le livrable est reçu et la mission clôturée selon le processus COORD. | Consulter le livrable et l'historique. |
| BLOQUEE | Une condition essentielle manque ou empêche l'avancement. | Afficher la cause et l'action nécessaire. La reprise est déclarée par le directeur lorsque la cause est résolue ; en cas de changement substantiel, après la nouvelle validation et retransmission. |

**Correspondance parcours / états.** Le parcours A couvre CADRAGE_EN_COURS, A_VALIDER, VALIDEE et PRETE_A_TRANSMETTRE. Le parcours B couvre EN_PRODUCTION, A_RECEVOIR et TERMINEE. BLOQUEE peut survenir dans l'un ou l'autre parcours ; la mission reprend dans son parcours d'origine à l'état antérieur au blocage, sauf disposition contraire (§5.2).

Une erreur technique ne doit pas être présentée comme un message du directeur ou du rédacteur. Elle ne doit pas faire progresser artificiellement l'état de la mission.

## 7. Création de la mission

La création d'une mission précède le parcours de cadrage : elle fixe le cadre du formulaire et du cadrage avant l'ouverture du chat pilote–directeur.

### 7.1 Type de mission

Le formulaire commence par le choix du type de mission : **Chat**, **Codage** ou **Document**.

- Le type choisi est **fixé à la création** et détermine les champs affichés ensuite. Il ne change pas en cours de mission : si le pilote s'aperçoit que le type ne convient pas, il ouvre une **nouvelle mission** du bon type ; aucune bascule de type n'est proposée sur une mission existante.
- Le champ séparé « Intention » est **supprimé**. Le besoin initial s'exprime dans le chat de cadrage ; le pilote ne recopie pas son besoin dans un champ avant de commencer.
- Pour le type **Chat** : les sélecteurs de sources et de dépôts (Chat, Drive, GitHub) sont **entièrement masqués**. Aucune source externe ni aucun dossier ne sont requis ; le dialogue de cadrage constitue l'entrée de la mission.
- Pour les types **Codage** et **Document** : seules les sources **compatibles** avec le type sont affichées ; la sélection d'une source n'est **obligatoire que si la mission en dépend**.

### 7.2 Niveau et choix des agents

Le formulaire propose trois niveaux : **Essai**, **Analyse** et **Excellent**.

- Chaque niveau est affiché avec une brève description de la profondeur et des moyens attendus.
- Dans cette version, les niveaux sont **affichés à titre informatif : aucune correspondance technique avec les connecteurs n'est mise en place**. Leur correspondance avec les profils réels des connecteurs sera définie ultérieurement à partir de leurs capacités réelles.

Les contrôleurs et rédacteurs sont présentés sous forme de **choix visuels compacts** :

- chaque choix montre le logo, le nom accessible du fournisseur et le rôle ;
- le bloc de choix ne dépasse pas la **moitié de la largeur de la fenêtre** sur grand écran ; sur mobile il s'adapte à la largeur disponible sans débordement ;
- le choix reste clair **même si les logos ne s'affichent pas** (le nom accessible suffit) ;
- contrôleur et rédacteur restent **distincts** lorsque le protocole l'exige.

## 8. Comportement du chat et de l'interface

### 8.1 Chat de cadrage

- Afficher une seule instance de la conversation active.
- Montrer visiblement l'étape actuelle parmi les cinq et l'état global de la mission.
- Afficher les réponses du pilote et les messages du directeur dans leur ordre réel.
- Faire progresser le cadrage jusqu'à l'objectif, la faisabilité, les étapes, le livrable et la validation ; ne pas s'arrêter après une question générique.
- Permettre la reprise du dialogue après rechargement, erreur transitoire ou changement d'appareil.
- Conserver un brouillon de synthèse actualisé à partir des réponses sans remplacer le dialogue par une duplication de ce brouillon.
- Après validation, le chat de cadrage est clos et affiché en historique : aucun nouveau message n'y est ajouté.

### 8.2 Éléments secondaires

Les documents déposés, le suivi de mission et le journal technique ne doivent pas répéter sous la conversation la fiche de mission ou des fragments du dialogue. Ils sont accessibles dans des panneaux ou sections secondaires adaptés à l'étape.

Pendant le cadrage, la zone de conversation reste prioritaire. Les documents sont proposés lorsqu'ils sont utiles comme entrée de mission ; leur formulaire ne doit pas encombrer l'écran par défaut. Le suivi d'exécution devient pertinent après transmission au rédacteur.

### 8.3 Messages d'erreur et comportement de l'interface

Les erreurs de sérialisation, de réseau ou de fournisseur LLM restent dans les diagnostics techniques. L'utilisateur voit un message compréhensible indiquant que la réponse n'a pas pu être traitée et si son message a été conservé. COORD ne doit ni afficher la trace technique brute dans le chat, ni présenter cette erreur comme une réponse du directeur, ni perdre silencieusement le message du pilote.

**Comportement attendu de l'interface en cas d'erreur :**

1. **Signalement :** le message d'erreur visible par l'utilisateur apparaît à l'emplacement où la réponse était attendue (ou en accompagnement du message concerné), formulé en langage courant, sans jargon technique ; la trace brute reste disponible uniquement dans le journal technique.
2. **Attribution :** l'erreur est visuellement distincte d'une prise de parole d'agent (mise en forme et libellé neutres, pas d'avatar directeur ou rédacteur) ; aucune réponse partielle ou corrompue n'est affichée comme un message d'agent.
3. **Préservation :** le texte saisi par le pilote reste affiché dans la zone de saisie ou conservé en brouillon ; si le message a été transmis au fournisseur mais que la réponse a échoué, l'interface indique que le message a été conservé et ne demande pas de le ressaisir.
4. **Reprise :** l'interface propose une action « réessayer » tant que l'erreur est récupérable ; après échec définitif, elle permet de reprendre le cadrage plus tard depuis l'état de mission conservé, sans créer de message conversationnel fictif côté directeur.
5. **État de la mission :** une erreur ne modifie jamais l'état de la mission ni les éléments de cadrage acquis ; l'affichage de l'étape courante reste celui d'avant l'erreur.

### 8.4 Identification visuelle des prises de parole

Chaque intervention dans un chat est identifiée par le nom du rôle qui parle et par un code couleur constant dans toute l'interface :

| Rôle | Préfixe affiché | Code couleur |
|---|---|---|
| Pilote | Pilote | Jaune |
| Directeur | Directeur | Bleu |
| Rédacteur | Rédacteur | Vert |

**Règles :**

- Chaque message affiché porte le préfixe du rôle et sa couleur, dans le chat de cadrage (pilote jaune, directeur bleu) comme dans le chat de production (directeur bleu, rédacteur vert).
- La couleur identifie le rôle, pas la personne : le directeur est toujours bleu, quel que soit le chat ou la mission.
- Les messages d'erreur technique restent neutres : aucun préfixe de rôle, aucune des trois couleurs de rôle (§8.3).
- Les couleurs de rôle sont réservées aux prises de parole des agents et du pilote ; les messages système (changements d'état, transmissions, réceptions) utilisent une présentation distincte.
- Le contraste et la lisibilité doivent être assurés sur écran mobile ; la couleur complète le préfixe mais le seul préfixe suffit à identifier l'auteur (l'identification ne repose jamais sur la couleur seule).
- Ces couleurs sont cohérentes partout où les rôles apparaissent : les deux chats, la fiche de mission et les vues de suivi.

## 9. Règles de dialogue des agents

### 9.1 Directeur (cadrage et production)

- Poser la prochaine question qui réduit le plus utilement l'incertitude sur la mission.
- Une question principale par tour, sauf si plusieurs éléments sont naturellement liés et faciles à répondre ensemble.
- Reformuler brièvement les décisions importantes et signaler explicitement ce qui reste à trancher.
- Distinguer la suggestion du directeur de la décision du pilote.
- Ne pas confondre objectif, étapes et livrable.
- Ne pas exiger des documents lorsqu'ils ne sont pas nécessaires.
- Pour une demande créative, aider à préciser l'intention, le genre, le périmètre et le résultat attendu, sans imposer des choix artistiques au pilote.
- Ne pas déclarer le cadrage terminé tant que les cinq étapes et la validation ne sont pas acquises.
- Ne pas déclarer une mission réalisable sans fondement suffisant.
- Conclure l'échange : lorsque le pilote valide la synthèse, le directeur ne poursuit pas la conversation dans le chat de cadrage.
- En production, arbitrer les questions du rédacteur à partir de l'ordre validé et retourner au pilote lorsque l'arbitrage engage un élément substantiel.

### 9.2 Rédacteur (production)

- Exécuter l'ordre de mission en s'appuyant sur ses éléments : objectif, périmètre, étapes, livrable, critères d'acceptation.
- Poser au directeur les questions nécessaires avant de commencer un travail qui dépend d'un élément ambigu ; ne pas combler seul une ambiguïté substantielle.
- Signaler sans délai une incohérence de l'ordre de mission, une source inaccessible ou une impossibilité d'exécution, plutôt que de produire un livrable hors sujet.
- Proposer des remises intermédiaires conformes au plan de travail et indiquer l'avancement.
- Appliquer les corrections demandées en distinguant ce qui relève de l'exécution (il l'applique) et ce qui relève de la mission (il le signale au directeur).
- Ne jamais considérer son travail terminé sans remise explicite dans l'espace de la mission.

## 10. Multi-missions

Un même pilote peut conduire plusieurs missions en parallèle. Chaque mission possède son propre identifiant, son chat de cadrage et son chat de production ; les états et les validations sont propres à chaque mission et ne se mélangent pas. Le pilote dispose d'une vue liste de ses missions, actives et terminées, permettant d'accéder à chacune sans confusion. Les rôles directeur et rédacteur sont rattachés à la mission, pas au pilote : les échanges d'une mission ne fuitent pas dans une autre.

## 11. Exemples de déroulement

### 11.1 Cas nominal (cadrage)

**Pilote :** « Je souhaite faire un roman sur le Moyen Âge. »

**Directeur :** « D'accord. Pour orienter le projet, souhaitez-vous plutôt une intrigue historique réaliste, une aventure, une romance ou autre chose ? »

Le directeur poursuit ensuite le cadrage sur l'intention, le cadre historique ou géographique et le périmètre utile, sans transformer ses propositions en décisions imposées. Il vérifie ensuite la faisabilité du travail demandé, définit avec le pilote les étapes d'écriture et clarifie le livrable. Le pilote peut demander, par exemple, un synopsis, un plan détaillé, un premier chapitre ou un manuscrit complet. Le directeur résume les choix, recueille la validation ; le chat de cadrage se clôt sur cette validation, puis le directeur rédige l'ordre de mission sans le chat et le transmet au rédacteur.

### 11.2 Cas limite : changement substantiel en production

Le rédacteur travaille sur un synopsis. Le pilote demande en cours de production un premier chapitre complet rédigé. Le directeur qualifie le changement de substantiel (le livrable change), suspend la production : la mission passe à BLOQUEE, le chat de production passe en lecture seule pour le rédacteur. Le directeur rouvre le cadrage avec le pilote, actualise livrable et critères, fait ré-évaluer la faisabilité si nécessaire, et obtient une nouvelle validation ; le chat de cadrage se referme. L'ordre mis à jour est retransmis au rédacteur avec une nouvelle version ; la mission repasse à EN_PRODUCTION.

### 11.3 Cas limite : échec de réception

Le rédacteur remet le livrable. Le directeur constate que deux critères d'acceptation sur cinq ne sont pas satisfaits. La réception est refusée : la mission reste en production, le directeur indique au rédacteur les corrections attendues en se référant aux critères convenus. Après remise corrigée, les critères sont recontrôlés ; s'ils sont tous satisfaits, la réception est acceptée et la mission passe à TERMINEE.

### 11.4 Cas limite : erreur technique en cours de cadrage

Le pilote envoie une réponse à l'étape 3 ; le fournisseur LLM échoue. L'interface affiche à l'emplacement de la réponse attendue un message neutre du type « La réponse n'a pas pu être traitée. Votre message a été conservé », distinct visuellement d'une prise de parole du directeur ; la trace de l'erreur va au journal technique. Le texte du pilote reste affiché, l'étape courante (3) et les éléments acquis restent inchangés ; un bouton « réessayer » est proposé. Après un échec définitif, le pilote peut quitter et reprendre plus tard la mission à l'étape 3 sans message fictif.

## 12. Glossaire fonctionnel

- **Validation :** accord explicite du pilote sur la synthèse de cadrage, confirmé par la cohérence vérifiée du directeur. Elle autorise la rédaction de l'ordre de mission et clôt le chat de cadrage.
- **Transmission :** remise de l'ordre de mission au rédacteur, enregistrée avec version et horodatage. Elle ouvre le chat de production.
- **Réception :** contrôle du livrable final critère par critère, consigné par le directeur, dont le pilote est l'arbitre final. Elle clôt la mission si elle est acceptée.
- **Changement substantiel :** modification de l'objectif, du périmètre, des étapes, du livrable ou des critères d'acceptation (définition complète au §5.1).
- **Type de mission :** catégorie choisie à la création (Chat, Codage ou Document), fixe pour toute la vie de la mission, qui détermine les champs du formulaire et les sources affichées (§7.1).

## 13. Critères de recette

1. Une intention brève peut être développée jusqu'aux cinq étapes du cadrage sans arrêt prématuré.
2. L'objectif, la faisabilité, les étapes, le livrable et la validation sont distinctement représentés.
3. Le directeur demande au pilote de choisir ou confirmer le livrable ; il ne le décide pas à sa place.
4. La synthèse de mission peut être corrigée avant validation ; une correction fait revenir au cadrage sur les éléments concernés sans perdre le reste.
5. La faisabilité peut être ré-évaluée lorsqu'un déclencheur listé au §3 survient (livrable, périmètre, sources/accès, contraintes), sans réinitialiser le cadrage.
6. Aucune mission n'est transmise au rédacteur avant validation explicite du pilote et cohérence vérifiée par le directeur.
7. L'ordre transmis est autonome et ne contient pas le verbatim du chat de cadrage.
8. Le chat de cadrage demeure conservé comme historique de la mission.
9. Après transmission, le travail se poursuit dans un chat distinct entre directeur et rédacteur, associé à la même mission.
10. Le directeur peut demander des corrections au rédacteur et contrôler le livrable selon les critères convenus.
11. Un changement substantiel retourne au cadrage pour décision du pilote et nouvelle validation ; le chat de production est suspendu en lecture seule pendant la re-validation.
12. Une réception refusée fait retourner la mission en production avec des corrections attendues ; une réception acceptée clôt la mission.
13. Le rédacteur peut signaler une incohérence ou une impossibilité de l'ordre de mission sans que cela soit traité comme un échec de sa part.
14. Une erreur technique brute n'apparaît jamais comme une prise de parole d'un agent ; le texte du pilote est préservé lors d'un échec récupérable ; une action de reprise est proposée et l'état de la mission reste inchangé.
15. La conversation, la fiche de mission et le journal ne sont pas dupliqués dans la page principale ; les éléments secondaires sont accessibles sans encombrer le cadrage.
16. Le parcours reste utilisable sur écran mobile.
17. Le pilote peut conduire plusieurs missions en parallèle et les lister sans confusion.
18. Chaque message du chat porte le préfixe de son rôle et sa couleur (pilote jaune, directeur bleu, rédacteur vert) ; l'identification reste correcte sans la couleur, et les erreurs techniques n'adoptent ni préfixe ni couleur de rôle.
19. Le formulaire de création commence par le choix du type (Chat, Codage, Document) ; aucun champ « Intention » séparé n'est demandé au pilote.
20. Pour une mission de type Chat, les sélecteurs de sources et de dépôts n'apparaissent pas ; pour Codage et Document, seules les sources compatibles sont affichées et la source n'est obligatoire que si la mission en dépend.
21. Le type est fixé à la création : aucun changement de type n'est proposé sur une mission existante ; le pilote ouvre une nouvelle mission.
22. Les trois niveaux (Essai, Analyse, Excellent) sont affichés avec leur description, sans effet technique dans cette version.
23. Le bloc de choix des contrôleurs et rédacteurs reste compact (au plus la moitié de la fenêtre sur grand écran, adapté au mobile), reste lisible sans les logos, et garde contrôleur et rédacteur distincts lorsque le protocole l'exige.
24. Le chat de cadrage se termine à la validation de la mission par le pilote : il est ensuite clos et conservé en historique, sans nouveau message du directeur ; en cas de changement substantiel, il est réouvert puis refermé à la nouvelle validation.

## 14. Hors périmètre

Cette spécification décrit le comportement fonctionnel visible et les transitions de mission. Elle ne fixe pas le fournisseur LLM, la correspondance technique des niveaux Essai / Analyse / Excellent avec les connecteurs, le schéma JSON interne, l'API HTTP, le stockage, les seuils tarifaires, les délais d'exécution ni la stratégie de déploiement. Ces éléments doivent être définis à partir de l'architecture réelle du dépôt et des contrats d'API existants avant implémentation.
