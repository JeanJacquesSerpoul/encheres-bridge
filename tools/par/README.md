# Audit du moteur contre le par

Tire un lot de donnes aléatoires, fait jouer l'enchère complète par le moteur,
calcule le **par** de chaque donne en double-mort, et publie un rapport HTML qui
isole les écarts entre les deux.

```bash
tools/par/run.sh              # 1 000 donnes, graine 20260906
tools/par/run.sh 5000 42      # 5 000 donnes, graine 42
```

```powershell
tools\par\run.ps1                        # 1 000 donnes, graine 20260906
tools\par\run.ps1 -Deals 5000 -Seed 42   # 5 000 donnes, graine 42
```

La sortie va dans `tools/par/out/` (non versionné) :

| Fichier | Contenu |
|---------|---------|
| `auctions.jsonl` | une ligne par donne : PBN, enchère, contrat final |
| `par.json` | l'analyse complète : table de levées, par, écarts, catégories |
| `rapport.html` | le rapport lisible, à ouvrir dans un navigateur |

Une même graine redonne exactement les mêmes donnes, donc les mêmes enchères et
le même rapport : deux révisions du moteur se comparent ligne à ligne.

## Banc de non-régression

La table de levées double-mort et le par ne dépendent **que de la donne**, pas
du moteur. Le banc les garde une fois pour toutes :
[`engine/testdata/par_bench.jsonl.gz`](../../engine/testdata/par_bench.jsonl.gz)
contient 12 000 donnes (graines 20260906, 42, 7 et 20261001), leurs tables et leur par.
[`TestParBenchmark`](../../engine/par_bench_test.go) rejoue les enchères avec
le moteur courant, note chaque contrat et fait le total des écarts au par en
IMP. Le tout prend quelques secondes, sans solveur.

**La règle** : le moteur est déterministe, le total est exact, et le test
échoue dès qu'il dépasse la référence
([`par_baseline.json`](../../engine/testdata/systems/sef/par_baseline.json)).
Un total plus bas passe, et le test rappelle de verrouiller le gain. Le banc
fait partie de `go test ./...`, qui tourne sur chaque PR (workflow `Tests`).

```bash
go test -run TestParBenchmark -v ./engine                   # le total et les six catégories
PAR_BENCH_UPDATE=1 go test -run TestParBenchmark ./engine   # réécrire la référence
```

Réécrire la référence est le seul moyen de faire accepter une dégradation : le
changement de `par_baseline.json` apparaît alors dans le diff de la PR,
avec son chiffre.

**Enchères forcing sans suite** : le banc compte aussi les enchères forcing
(F1, FM, REL, ASK, TO) suivies d'une passe adverse, après lesquelles le
partenaire passe faute de règle : une séquence que les règles ont oubliée. Le
compte est dans la référence (`forcingGaps`, zéro aujourd'hui) et le test
échoue dès qu'il augmente, en listant les règles en cause. Si l'on intervient
par-dessus, le partenaire est libre et rien n'est compté.

**Comparer deux versions du moteur en quelques secondes** : `PAR_BENCH_OUT`
écrit les donnes rejouées au format de `par.json`, que lit
[`compare.js`](compare.js). Chaque donne y porte en plus `rules`, l'identifiant
de la règle de chaque enchère dans l'ordre de la table (`""` pour une passe
faute de règle), et `forcingGaps` s'il y a lieu : de quoi rattacher une perte
aux règles qui l'ont produite.

```bash
PAR_BENCH_OUT=/tmp/avant.json go test -run TestParBenchmark -count=1 ./engine
# … modification du moteur …
PAR_BENCH_OUT=/tmp/apres.json go test -run TestParBenchmark -count=1 ./engine
node tools/par/compare.js /tmp/avant.json /tmp/apres.json
```

**Ajouter des donnes** : lancer un audit avec une nouvelle graine, puis
reconstruire le fichier avec [`bench-export.js`](bench-export.js) en lui
passant chaque graine avec son `par.json`. Le moteur n'entre pas dans le
fichier : seules comptent la donne, la table et le par.

```bash
tools/par/run.sh 5000 99
node tools/par/bench-export.js engine/testdata/par_bench.jsonl.gz \
  20260906=… 42=… 7=… 99=tools/par/out/par.json
PAR_BENCH_UPDATE=1 go test -run TestParBenchmark ./engine
```

Garder des graines qui n'ont servi à aucun réglage : un seuil calibré sur une
partie du banc y gagne mécaniquement, et seules les autres graines disent si
le gain est réel.

## Match entre deux versions des règles

L'écart au par est une distance : il compte comme une perte tout ce qui éloigne
du par, y compris ce qu'un camp **prend** à l'autre. Contrer une surenchère
adverse trop haute rapporte 500 au lieu de 100, mais le par, lui, suppose que
l'adversaire ne l'aurait pas faite : le total monte. Pour savoir si une
modification fait gagner, on joue un **match par quatre** :

```bash
tools/par/match.sh                 # rules.yaml courant contre celui de main, système sef
tools/par/match.sh main~5 new      # contre une autre révision, pour un autre système
```

[`TestParMatch`](../../engine/par_match_test.go) joue chaque donne à deux
tables : les nouvelles règles en NS contre les anciennes, puis en EO. La
différence des deux marques, convertie en IMP, est comptée du point de vue des
nouvelles règles : positif, elles battent les anciennes. Le résultat est donné
avec son erreur type (un bilan inférieur à deux erreurs types ne prouve rien) et
détaillé par règle : celle de l'enchère où les deux tables se séparent.

Deux lots sont joués, chacun avec son total :

- **le banc**, sur lequel les règles sont réglées ;
- **les donnes de contrôle**
  ([`par_holdout.jsonl.gz`](../../engine/testdata/par_holdout.jsonl.gz)), 50 000
  donnes de la graine 77001. Ne pas y régler de seuil : un gain qui n'existe
  que sur le banc est un sur-ajustement. Le lot est plus gros que le banc parce
  qu'une modification ne change l'enchère que de quelques donnes sur mille : il
  en faut beaucoup pour que le total dépasse son erreur type.

Les deux totaux portent sur des nombres de donnes différents : pour les
comparer, les ramener à mille donnes. Ne lire le contrôle qu'une fois le réglage
sur le banc terminé : le consulter après chaque essai reviendrait à régler
dessus.

Seul le match joue tout le contrôle ; les tests de `go test ./...` qui s'en
servent s'en tiennent aux 2 000 premières donnes.

Pour l'agrandir encore, garder la graine et augmenter le nombre de donnes : les
premières ressortent à l'identique. Le solveur n'occupant qu'un cœur, découper
le calcul (13 processus : une quarantaine de minutes pour 50 000 donnes) :

```bash
mkdir -p /tmp/h/in
PAR_AUDIT_DEALS=50000 PAR_AUDIT_SEED=77001 PAR_AUDIT_OUT=/tmp/h/a.jsonl \
  go test -run TestParAuditDump -count=1 ./engine
split -l 250 -d -a 3 /tmp/h/a.jsonl /tmp/h/in/c
ls /tmp/h/in | xargs -P 13 -I{} node tools/par/audit.js /tmp/h/in/{} /tmp/h/out/{}
node tools/par/bench-export.js engine/testdata/par_holdout.jsonl.gz \
  $(printf '77001=%s ' /tmp/h/out/*/par.json)
```

**Gains factices.** Quand l'adversaire contre une enchère forcing et qu'aucune
règle n'y répond, le partenaire passe : les anciennes règles jouent leur enchère
conventionnelle contrée et chutent lourdement. C'est un trou chez elles, pas un
mérite des nouvelles. Le bilan isole ces donnes (« dont … IMP ») ; seul le reste
compte. `PAR_MATCH_OUT=<fichier>` liste toutes les donnes enchéries autrement,
avec dans `gap` l'enchère forcing ainsi abandonnée.

Ce que le match ne dit pas : la levée est comptée en double-mort, et
l'adversaire garde les anciennes règles, sans s'adapter aux nouvelles. Seules
les règles sont comparées ; une modification du code Go s'applique aux deux
tables. Le match n'est pas une assertion : le banc de non-régression reste le
garde-fou de la CI, et un bilan positif est l'argument pour accepter une hausse
de l'écart au par.

## Comparer deux révisions du moteur

```bash
cp -r tools/par/out /tmp/avant       # audit de référence
# … modification du moteur, puis nouvel audit avec la même graine
tools/par/run.sh
node tools/par/compare.js /tmp/avant/par.json tools/par/out/par.json
```

[`compare.js`](compare.js) vérifie que les deux audits portent sur les mêmes
donnes, puis affiche l'écart moyen au par avant et après, les six catégories
(nombre de donnes et IMP qu'elles coûtent) et les donnes dont l'enchère a
changé : les plus grands gains, puis les plus grandes pertes (`--all` pour la
liste complète).

## Les deux moitiés

**Les enchères** viennent de `TestParAuditDump` (voir
[`audit_par_test.go`](../../engine/audit_par_test.go)), un harnais et non une
assertion : il est ignoré tant que `PAR_AUDIT_OUT` ne désigne pas un fichier, si
bien que `go test ./...` n'en voit rien. Les donnes sortent de `randomDeal`, le
donneur et la vulnérabilité du numéro d'étui (rotation de seize), l'enchère de
`NewEngine(d).Run()`.

**Le par** est calculé par [`audit.js`](audit.js) et [`par.js`](par.js). Les
levées double-mort viennent du solveur DDS compilé en WebAssembly qu'embarque
déjà le client (`cli/dds_web_wasm.js`) : il s'exporte en UMD, donc `require()`
suffit sous Node, sans navigateur ni isolation cross-origine. Comptez environ
quatre minutes pour mille donnes.

## Comment le par est calculé

Chacun leur tour, en partant du donneur, les camps font **l'enchère la moins
chère qui améliore leur marque** : un contrat qu'ils tiennent en double-mort, ou
un sacrifice contré qui coûte moins que le contrat adverse. Les défenseurs
contrent tout contrat qui chute et ne contrent jamais un contrat qui passe —
contrer un contrat qui passe ne ferait que payer le déclarant. L'enchère montant
strictement, la boucle s'arrête ; le dernier contrat annoncé est celui du par.

`par.js` n'a aucune entrée-sortie : il prend la table de levées et la
vulnérabilité, et rend le contrat du par, sa marque et le barème (levées,
surlevées, chutes contrées ou non, primes de manche et de chelem, conversion en
IMP).

## Les six écarts du rapport

Une donne peut en cumuler plusieurs.

| # | Écart | Règle |
|---|-------|-------|
| 1 | Camp déclarant inversé | le contrat final et celui du par sont joués par des camps différents |
| 2 | Couleur différente du par | la dénomination du dernier contrat annoncé diffère de celle du par |
| 3 | Chelem demandé, impossible | palier 6 ou 7 annoncé, et le contrat chute en double-mort |
| 4 | Chelem manqué | arrêt sous le palier de 6 alors qu'un camp encaisse douze levées |
| 5 | Manche demandée, impossible | 3SA, 4 en majeure ou 5 en mineure annoncé, et le contrat chute |
| 6 | Manche manquée | arrêt sous la manche alors qu'un camp réalise une manche |

Les catégories 1 et 2 sont les plus peuplées, et une bonne part de leurs donnes
est saine : le par est souvent un **sacrifice** adverse, que le moteur n'a aucune
raison d'annoncer si personne ne l'y pousse. Le rapport affiche le nombre de pars
qui sont des sacrifices, pour situer ce bruit de fond.

## Lire le rapport

Le rapport s'ouvre sur la vue d'ensemble (contrats tenus, marque égale au par,
écart moyen en IMP, distribution des paliers), puis six onglets, un par écart.
Chaque ligne se déplie sur le diagramme des quatre mains, la séquence d'enchères
et la table des levées double-mort, où le contrat joué et celui du par sont
repérés.

`Δ IMP` compare la marque réellement obtenue à celle du par, vue de NS. Un écart
positif veut dire que NS a fait **mieux** que le par : le par suppose les deux
camps parfaitement compétitifs, or l'adversaire n'a pas toujours trouvé le
sacrifice que le double-mort autorisait.
