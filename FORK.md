# Ce fork : boîtes Outlook, Hotmail et Live

Fork de [louis49/purgatorius](https://github.com/louis49/purgatorius) (AGPL-3.0-or-later,
même licence). Il ajoute les boîtes Outlook.com (adresses Outlook, Hotmail, Live) à côté
de Gmail, deux images Docker pour utiliser l'application depuis un navigateur (un bureau
à distance, ou une vraie version web derrière une page de connexion), et les
autres messageries IMAP (Orange, Free, Infomaniak, ou un serveur saisi à la main) : en
lecture partout, avec les mêmes actions qu'Outlook quand le serveur désigne lui-même sa
corbeille (Free).

Pour Gmail, la synchro, le Purgatoire et la mise à la corbeille sont ceux du projet
d'origine, inchangés. Le fork y ajoute des lectures (aperçu, recherche dans le texte,
désinscription, Newsletters, signalement) : voir « Gmail : ce que le fork ajoute ».

## Avancement

| Étape | Contenu | État |
|---|---|---|
| 1 | Connexion Microsoft, contrôle de la boîte (dossiers, nombre de messages) | fait |
| 2 | Lecture des messages dossier par dossier, carte, Purgatoire | fait |
| 3 | Purgatoire vers la corbeille d'Outlook, vidage de la corbeille | fait |
| 4 | Image Docker | faite, construite et utilisée sur Unraid |
| 5 | Autres messageries IMAP (Orange, Free, Infomaniak, autre serveur), en lecture | fait ; contrôle, synchro et carte confirmés sur une vraie boîte Free |
| 6 | Écritures dans ces boîtes quand le serveur désigne sa corbeille (Free) : corbeille, indésirables, vidages, désinscription, expéditeurs bloqués | fait, essayé sur un faux serveur réglé comme celui de Free seulement |
| 7 | Écritures quand le serveur ne désigne pas sa corbeille (Orange) : dossiers confirmés par la personne | à faire, après le contrôle d'une vraie boîte Orange |
| 8 | Signalement d'un message à Signal Spam (boîtes Outlook et autres messageries IMAP) | fait ; un signalement envoyé depuis une vraie boîte Hotmail a été accepté par Signal Spam et retrouvé dans l'espace du compte, avec le bon expéditeur et le bon objet |
| 9 | Version web : l'application servie directement au navigateur (HTTPS, page de connexion), sans bureau à distance | faite ; image construite et utilisée sur un vrai serveur Unraid, avec de vraies boîtes Hotmail et Free |
| 10 | Version web : plusieurs personnes, chacune avec son espace (un moteur et un dossier par personne, gestion par l'administrateur) | faite ; image construite et essayée sur un vrai serveur Unraid |
| 11 | Version web : mise en page pour téléphone (une colonne, tiroir, vue Liste, actions en bas, appui long, bouton Retour) | faite ; vérifiée ici sur un téléphone simulé, puis confirmée sur un vrai téléphone Android (Chrome) |
| 12 | Préparation de la publication : plus d'identifiant Microsoft emprunté dans le code, modèle Unraid et `ca_profile.xml`, image construite et publiée par GitHub, numéro de version, lien vers le code source | faite ; le flux GitHub a construit et publié l'image 1.0.0 ; le modèle n'a pas encore servi dans Unraid |
| 13 | Vue Liste sur ordinateur (sélecteur Carte / Liste, mêmes gestes que la carte) ; reconnexion d'une boîte Outlook déjà remplie | faite ; vérifiée ici, la reconnexion confirmée sur une vraie boîte Hotmail |
| 14 | Publication : dépôt public, première image publiée, soumission aux Community Applications d'Unraid | dépôt public et image 1.0.0 publiée, utilisée sur un vrai serveur Unraid ; la connexion Microsoft avec l'identifiant du fork est confirmée sur une vraie boîte Hotmail ; soumission aux Community Applications à faire |
| 15 | Relecture de sécurité, version 1.0.1 : limite des essais de connexion refaite, sceau de l'administrateur calculé sur l'empreinte de son mot de passe, Go repris à son dernier correctif à chaque construction de l'image | faite ; vérifiée ici sur le vrai binaire (voir « Relecture de sécurité ») ; l'image n'a pas été construite ici (pas de Docker) |
| 16 | Gmail au niveau d'Outlook, première livraison : aperçu d'un message, recherche dans le texte, désinscription, écran Newsletters, signalement à Signal Spam ; versions d'essai sous leur propre numéro ; puis liste des libellés et filtre par libellé ; puis spam et corbeille montrés à part | faite (version 1.0.2) ; essayée sur une vraie boîte Gmail au fil des versions d'essai 1 à 3 |
| 17 | Gmail : vidage du spam et de la corbeille, mise en spam, expéditeurs bloqués | fait (version 1.0.2) ; essayé sur une vraie boîte Gmail avec la version d'essai 4 |

Une boîte Outlook se synchronise, s'explore dans la carte, alimente le Purgatoire, et
celui-ci se vide dans la corbeille d'Outlook. Tout a été vérifié contre un faux serveur
Outlook ; la synchro l'a aussi été sur une vraie boîte Hotmail, où l'écriture dans la
boîte, la liste des dossiers, l'aperçu d'un message et la recherche (rapide et dans le
texte des mails) ont ensuite été essayés avec succès. Le déplacement au courrier
indésirable n'a été essayé que sur le faux serveur. Pour la désinscription, la lecture de
ce que proposent les expéditeurs a été essayée avec succès sur la vraie boîte (en un clic
ou lien seulement) ; l'envoi d'une demande et la visite d'un lien ne l'ont été qu'avec de
faux sites en test automatique. La synchro automatique, les expéditeurs bloqués et l'écran
Newsletters ont été installés et utilisés sur la vraie boîte, sans retour détaillé sur
chacun. Le vidage du courrier indésirable, l'écran Administration (historique, réglages,
thèmes, mode daltonien) et les sections repliables n'ont été essayés que sur le faux
serveur. Autres messageries IMAP : le contrôle de la boîte, la synchro et la carte ont
été confirmés sur une vraie boîte Free ; les écritures dans une telle boîte et le vidage
de la corbeille depuis la liste des dossiers n'ont été essayés que sur un faux serveur
réglé comme celui de Free. Aucune vraie boîte Orange ou Infomaniak n'a encore été lue. Le
signalement à Signal Spam a été essayé contre un faux service, puis une fois sur le vrai :
le signalement d'un message d'une vraie boîte Hotmail a été accepté et figure dans
l'espace du compte sur signal-spam.fr (expéditeur et objet exacts), suivi du déplacement
au courrier indésirable et du blocage de l'expéditeur. Le format de la demande vient du
code du module Thunderbird officiel (version de 2021). Le signalement depuis une boîte
en lecture seule ou depuis une autre messagerie IMAP n'a été essayé que sur le faux
service. La version web (voir plus bas) a été utilisée sur un vrai serveur avec de
vraies boîtes pour une seule personne ; à plusieurs personnes, elle n'a été essayée
qu'ici.

## Boîtes Outlook : ce qui diffère de Gmail

Gmail expose toute la boîte dans « Tous les messages ». Une boîte Outlook est la réunion
de ses dossiers, lus l'un après l'autre en IMAP standard, en lecture seule.

- **Tous les dossiers entrent dans la carte**, corbeille, courrier indésirable et boîte
  d'envoi compris : la carte montre tout ce qui occupe la boîte.
- **Axe « Dossier »** à la place de l'axe « Catégorie », propre à Gmail. Les dossiers par
  défaut portent leur nom français (IMAP les nomme `Inbox`, `Sent`, `Deleted`, `Junk`...),
  les autres gardent le leur.
- **Liste des dossiers** dans la colonne de gauche, sous les comptes : tous les dossiers,
  avec ce que la carte montre de chacun (nombre et taille, mêmes filtres que la carte).
  La carte dessine les dossiers à proportion : un dossier de quelques messages n'y est
  qu'un trait, un dossier vide n'y est pas. Dans la liste, chacun a sa ligne (les vides
  en gris) et un clic entre dans le dossier, l'axe « Dossier » passant en tête. Le titre
  replie la liste. Gmail n'a pas de dossiers : rien n'y change.
- **Aperçu d'un message** : dans la liste des messages, le panneau de droite propose
  « Afficher le message ». Le texte et la liste des pièces jointes (nom et taille) sont
  alors lus dans la boîte, à la demande, et l'aperçu suit ensuite le message choisi
  jusqu'à ce qu'on le masque. Voir « Aperçu d'un message » plus bas.
- **Purgatoire** : un message déplacé d'un dossier à un autre depuis Outlook est, pour
  IMAP, supprimé puis recréé : il est relu, et sort du Purgatoire s'il y était. Même effet
  si le dossier est renommé.
- **Lu / non lu** : relu en entier à chaque synchro (le serveur n'a pas CONDSTORE), les
  messages eux-mêmes ne sont lus qu'une fois.
- **Jeton d'accès** : redemandé à chaque connexion. Si la session tombe en cours de
  route, la synchro se reconnecte et reprend où elle en était.
- **Message que le serveur ne sait pas rendre** : refusé (NO) ou fatal à la connexion, il
  est isolé puis écarté, et retenté à la synchro suivante. Le journal en donne le nombre.
  Tant qu'il en reste, le Purgatoire n'est pas nettoyé des messages disparus.
- **Débit limité par Microsoft** (« Request is throttled ») : la synchro attend le temps
  demandé, trois fois au plus par lot, puis s'arrête avec un message ; elle reprend plus
  tard au même endroit.
- **Connexion expirée** (jeton de rafraîchissement périmé ou révoqué, ou identifiant
  d'application changé) : le bouton « Reconnecter le compte », sous le message de la
  carte ou de l'écran de synchro, ouvre l'écran de connexion déjà rempli (nom, adresse
  et couleur du compte, adresse verrouillée) ; il ne reste qu'à se connecter chez
  Microsoft. Ajouter de nouveau le compte avec la même adresse revient au même. La
  carte et le Purgatoire sont conservés.

## Recherche par mots

Un champ « Rechercher » au-dessus de la carte. C'est un filtre de plus, à côté de la
boîte et de l'état de lecture : la carte, la liste des dossiers et la liste des messages
ne montrent plus que les messages retenus, et l'envoi au Purgatoire n'emporte qu'eux.

- **Recherche rapide**, pour tous les comptes (Gmail compris). Elle lit le cache :
  objet, nom et adresse de l'expéditeur, premier destinataire. Sans connexion, au fil de
  la frappe. Casse et accents sont ignorés (« reunion » trouve « Réunion ») ; plusieurs
  mots doivent tous être présents ; un mot peut être un morceau de mot.
- **Recherche dans le texte des mails**, sur demande (bouton « Chercher aussi dans le
  texte des mails »), pour toutes les boîtes. Le cache ne contient pas le texte : c'est
  le serveur qui cherche (`SEARCH BODY`), dossier par dossier (dans « Tous les
  messages » pour Gmail), en lecture seule (`EXAMINE`), sans rien télécharger. Les messages trouvés s'ajoutent à ceux de la
  recherche rapide ; ils sont gardés en mémoire seulement, pour les mots cherchés.
- **Accents** : Outlook.com ne cherche que de l'ASCII (il refuse `CHARSET UTF-8`). Un
  mot accentué lui est donc envoyé sans ses accents, et l'interface le dit. Ce qu'il
  trouve alors dépend de son index.
- **Portée** : les messages connus de la dernière synchro. Un dossier renuméroté depuis,
  ou que le serveur refuse de fouiller, est sauté et signalé.
- **Garde-fous** : l'envoi d'un bloc au Purgatoire compare toujours ce qui part à ce qui
  était affiché ; sous recherche, un écart n'envoie rien. La revue du Purgatoire ne suit
  pas la recherche : elle montre tout le Purgatoire.

## Boîtes Outlook : aperçu d'un message

L'aperçu montre le texte du message et la liste de ses pièces jointes. Il ne remplace
pas Outlook : ni image, ni lien, ni mise en forme.

- **Lecture seule.** Le dossier est ouvert par `EXAMINE`, le contenu demandé par
  `BODY.PEEK` : le message n'est pas marqué comme lu. Deux lectures par message : sa
  structure (`BODYSTRUCTURE`), puis le début de sa partie texte (256 Ko au plus).
- **Aucune pièce jointe n'est téléchargée.** Leur nom et leur taille viennent de la
  structure du message. La taille affichée est celle du fichier, estimée : une pièce
  jointe voyage en base64 et pèse dans le message environ 37 % de plus que le fichier.
  Une image placée dans le corps du message (logo, signature) est signalée comme telle.
- **Texte seul.** La version texte du message est préférée. S'il n'en a pas, sa version
  HTML est réduite à son texte : balises, styles et scripts sont retirés, les liens
  perdent leur adresse, les images disparaissent. Le résultat est affiché tel quel,
  jamais interprété : rien ne peut appeler l'extérieur (pas de pixel espion). Le texte
  est borné à 20 000 caractères.
- **Rien n'est gardé.** Ni le texte ni les noms de fichiers ne vont dans le cache, sur
  le disque ou dans le journal (qui ne note que des nombres).
- **Garde-fous.** Le message est lu là où la dernière synchro l'a vu ; si son dossier a
  été renuméroté depuis (`UIDVALIDITY`), rien n'est lu et une synchro est demandée. S'il
  n'y est plus, l'aperçu le dit.
- **Message que le serveur ne sait pas décrire** (`BODYSTRUCTURE` refusé) : le début du
  message brut est lu et découpé sur place ; la liste des pièces jointes peut alors
  être incomplète, et l'aperçu le signale.
- **Jeton d'accès** : celui du premier aperçu ressert cinq minutes, en mémoire
  seulement, pour ne pas en redemander un à chaque message. Un aperçu demandé pendant
  qu'un autre est en cours l'annule.

Gmail garde son bouton « Ouvrir dans Gmail », et a le même aperçu juste dessous (voir
« Gmail : ce que le fork ajoute »).

## Boîtes Outlook : écrire dans la boîte

Quatre actions modifient la boîte, chacune avec sa confirmation. Les deux premières sont
dans la revue du Purgatoire, la troisième dans le menu des actions de la liste des
messages, la quatrième dans la liste des dossiers. Une seule écriture se fait sans confirmation à chaque fois : celle des
expéditeurs bloqués (voir plus bas), qui n'existe que si la personne en a bloqué. Rien
d'autre n'écrit jamais : la synchro, automatique ou non, reste en lecture seule.

**Mettre à la corbeille.** Le Purgatoire est détaillé dossier par dossier, avec une case
par dossier : seuls les dossiers cochés partent dans la corbeille d'Outlook (`UID MOVE`).
Les messages déjà dans la corbeille ne se cochent pas et restent au Purgatoire, la boîte
d'envoi n'est jamais déplacée. Rien n'est supprimé : Outlook.com garde sa corbeille
30 jours.

**Vider la corbeille.** Depuis la revue du Purgatoire, ou depuis la liste des dossiers :
une icône au bout de la ligne de la corbeille, à côté de celle du courrier indésirable,
montrée seulement quand la corbeille n'est pas vide. Suppression définitive (`\Deleted`
puis `UID EXPUNGE`) de toute la corbeille et de ses sous-dossiers, après une confirmation
qui en donne le nombre et la taille. Depuis la liste des dossiers, c'est la même fenêtre
que pour les indésirables : huit expéditeurs les plus présents, avertissement qu'il n'y a
aucun retour en arrière, bouton qui supprime sans le focus, et rien n'est supprimé si la
corbeille a changé entre l'affichage et la confirmation. Ne sont supprimés que les messages vus à la dernière synchro : ce qui est arrivé
à la corbeille depuis n'est pas touché. Les sous-dossiers vidés ne sont pas supprimés.
Purgatorius ne sait pas restaurer ces messages ; Outlook.com propose en principe encore
30 jours « Récupérer les éléments supprimés de ce dossier », sans garantie par IMAP.

**Mettre en indésirables.** Les messages choisis dans la liste partent dans le dossier
de courrier indésirable d'Outlook (`UID MOVE`), sans passer par le Purgatoire. La fenêtre
de confirmation dit combien partent ; ceux qui y sont déjà et ceux de la boîte d'envoi ne
bougent pas. Rien n'est supprimé par Purgatorius, mais Outlook.com supprime de lui-même
ce dossier au bout de 30 jours. L'expéditeur n'est pas bloqué : la liste des expéditeurs
bloqués d'Outlook n'est pas accessible en IMAP.

**Vider les indésirables.** Dans la liste des dossiers, une icône au bout de la ligne du
courrier indésirable, montrée seulement quand le dossier n'est pas vide (quels que soient
les filtres de la carte). Suppression définitive (`\Deleted` puis `UID EXPUNGE`) de tout
le courrier indésirable et de ses sous-dossiers : les messages ne passent pas par la
corbeille. La fenêtre de confirmation donne le nombre et la taille, liste les huit
expéditeurs les plus présents du dossier (ceux que la personne a bloqués sont signalés),
pour repérer un message classé à tort, et avertit qu'il n'y a aucun retour en arrière. Le
bouton qui supprime n'a jamais le focus à l'ouverture. Ne sont supprimés que les messages
vus à la dernière synchro ; si le dossier a changé entre l'affichage et la confirmation,
rien n'est supprimé et le contenu à jour est réaffiché. À tenir pour définitif :
Purgatorius ne sait pas restaurer ces messages, et rien ne garantit qu'Outlook le puisse.
Vider le dossier ne débloque personne.

Garde-fous communs :

- le nombre confirmé à l'écran est transmis : si le cache a changé entre-temps, rien
  n'est fait ;
- tout est vérifié avant la première écriture : numérotation du dossier (UIDVALIDITY)
  identique à celle du cache, puis chaque message relu par sa date de réception. Un
  message absent sort du cache et du Purgatoire, un message dont la date ne correspond pas
  est laissé en place. La taille n'est que comparée pour le journal : Exchange peut
  l'estimer différemment d'une lecture à l'autre ;
- le serveur a le dernier mot sur le rôle des dossiers : rien ne part d'un dossier qu'il
  donne pour la corbeille ou la boîte d'envoi, et le vidage ne touche que le dossier
  d'attribut `\Trash` et ses sous-dossiers, jamais un dossier seulement nommé comme une
  corbeille. De même le courrier indésirable est le dossier d'attribut `\Junk` : sans
  lui, rien n'y est déplacé, et son vidage ne touche que ce dossier et ses sous-dossiers ;
- un lot refusé par le serveur est rejoué puis coupé en deux : seuls les messages refusés
  un par un restent en place ;
- la synchro du compte est arrêtée pendant l'écriture, et relancée ensuite : les messages
  déplacés réapparaissent dans la corbeille. Le vidage attend la fin de cette synchro.

## Boîtes Outlook : actions sur des messages

Dans la liste des messages d'une boîte Outlook, un clic droit sur une ligne (ou sur une
sélection) ouvre un menu : afficher le message, envoyer au Purgatoire, mettre en
indésirables, se désinscrire. Le bouton « Actions » de la barre de sélection ouvre le même
menu pour les lignes cochées. La revue du Purgatoire ne l'a pas. Un compte Gmail a ce
menu sans ce qui écrit dans la boîte dossier par dossier : afficher le message, envoyer
au Purgatoire, se désinscrire, signaler à Signal Spam.

**Se désinscrire.** Pour chaque expéditeur des messages choisis (20 au plus par fois),
Purgatorius lit dans son message reçu le plus récent les en-têtes `List-Unsubscribe` et
`List-Unsubscribe-Post` (lecture seule, `EXAMINE` et `BODY.PEEK`), puis montre ce que
l'expéditeur propose :

- **désinscription en un clic** (RFC 8058) : la ligne est cochée, et après confirmation
  Purgatorius envoie lui-même la demande au site annoncé, un `POST` de corps
  `List-Unsubscribe=One-Click` ;
- **lien seulement** : le lien est affiché et se copie. Un lien `https` peut aussi être
  ouvert depuis Purgatorius (voir plus bas) ;
- **adresse e-mail seulement** : l'adresse est affichée ; Purgatorius n'envoie jamais de
  mail ;
- rien : c'est dit.

Une fois la demande acceptée, tous les mails de l'expéditeur peuvent partir au Purgatoire
en un bouton.

L'adresse d'une demande vient d'un mail, donc d'un inconnu. Elle est traitée comme
hostile :

- `https` seulement, port 443 seulement, vers un nom de domaine (ni adresse IP, ni nom
  local, ni identifiant dans l'adresse) ;
- à l'ouverture de la connexion, l'adresse réellement jointe doit être sur l'Internet
  public : rien ne part vers le réseau local, la machine elle-même ou une plage réservée,
  même si le nom de domaine y mène ;
- aucune redirection n'est suivie, aucun cookie ni identifiant n'est envoyé, la réponse
  n'est pas lue au-delà de son code ;
- l'adresse reste côté application entre la lecture et la demande : l'interface n'en
  reçoit que le nom du site, et une demande préparée ne sert qu'une fois ;
- 20 secondes au plus par demande, 4 demandes en même temps au plus.

**Ouvrir le lien depuis Purgatorius.** Dans le conteneur, le lien copié reste dans le
presse-papiers de l'application : il n'arrive dans celui du navigateur que si l'interface
web sait le transmettre (voir Docker). Pour s'en passer, le bouton « Ouvrir le lien depuis
Purgatorius » visite le lien à la place de la personne, comme un navigateur sans mémoire :
un `GET`, avec les mêmes exigences que ci-dessus, sauf que les redirections sont suivies
(5 au plus), chacune soumise aux mêmes vérifications, sans cookie ni page d'origine. La
fenêtre montre ensuite le début de ce que le site a répondu, en texte seul (600 caractères
au plus, sans menus ni pieds de page ; la page n'est jamais affichée ni exécutée).

Ce n'est pas une garantie : certains sites désinscrivent dès la visite, d'autres attendent
un clic sur un bouton de leur page, et une page qui ne s'affiche qu'avec JavaScript ne
renvoie aucun texte. C'est à la personne de lire la réponse ; dans les deux derniers cas,
il faut ouvrir le lien dans un vrai navigateur. Un lien visité ne sert qu'une fois, sauf
si le site n'a pas pu être joint.

À savoir : une demande part de l'adresse IP de la machine qui fait tourner Purgatorius,
et elle confirme à l'expéditeur que l'adresse est lue. C'est sans conséquence pour une
lettre d'information à laquelle on s'est abonné ; pour un vrai spam, mieux vaut « Mettre
en indésirables », ce que la fenêtre rappelle.

## Synchro automatique

Tant que l'application tourne, chaque compte déjà synchronisé une première fois est relu
toutes les heures (Gmail comme Outlook). Dans le conteneur, c'est en permanence, que la
page web soit ouverte ou non. La case « Automatique, toutes les heures », au pied de la
colonne de gauche, la coupe pour tous les comptes ; elle est cochée par défaut. La
fréquence se règle dans l'écran Administration (30 minutes, 1, 3 ou 12 heures).

- Un compte n'est pas relancé pendant qu'une synchro ou une écriture le concerne.
- Elle attend cinq minutes sans action à l'écran : la carte et la liste se rechargent à
  la fin d'une synchro, ce qui ferait perdre une sélection en cours.
- Un compte en échec (réseau coupé, connexion Microsoft à refaire) n'est retenté qu'une
  fois par période.
- La première synchro d'un compte reste à lancer à la main.

## Boîtes Outlook : expéditeurs bloqués

La liste des expéditeurs bloqués d'Outlook n'est pas accessible en IMAP. Purgatorius
tient donc la sienne, par compte, gardée avec le Purgatoire (elle survit à un cache
refait). On bloque depuis le clic droit sur un mail (« Bloquer l'expéditeur », avec
confirmation) ou depuis l'écran Newsletters. Le blocage porte sur l'adresse exacte.

Après chaque synchro réussie, les messages de ces expéditeurs partent au courrier
indésirable, par le même déplacement vérifié que « Mettre en indésirables ». Seuls sont
concernés les messages reçus qui sont dans la boîte de réception, arrivés depuis le
blocage, hors Purgatoire. Ni les messages déjà là au moment du blocage, ni ceux rangés
dans un autre dossier.

C'est la seule écriture faite sans confirmation à chaque fois. Elle est bornée et
tracée :

- au-delà de 100 messages à déplacer d'un coup (seuil réglable à la baisse dans l'écran
  Administration), rien ne part : un avis le dit, et
  l'onglet Bloqués propose de confirmer ;
- chaque application est annoncée à l'écran et inscrite au journal (date, expéditeur,
  nombre), visible dans l'onglet Bloqués ; le journal garde les 500 dernières lignes ;
- un message que le serveur refuse de déplacer reste en place, c'est dit, et il est
  retenté à la synchro suivante ;
- débloquer arrête les déplacements à venir ; ce qui est déjà au courrier indésirable y
  reste.

À savoir : Outlook.com supprime de lui-même le courrier indésirable au bout de 30 jours.
Un message légitime d'une adresse bloquée par erreur serait donc perdu s'il n'est pas
récupéré avant, depuis Outlook. Et il faut débloquer l'adresse d'abord : remis dans la
boîte de réception sans cela, il repartirait à la synchro suivante.

## Boîtes Outlook : écran Newsletters

Le bouton « Newsletters » de la colonne de gauche ouvre la liste des 100 plus gros
(nombre réglable dans l'écran Administration)
expéditeurs du compte (messages reçus, hors Purgatoire, corbeille et courrier
indésirable), avec ce que chacun propose pour s'en désabonner.

- **Analyse.** À la première ouverture, puis sur « Actualiser », Purgatorius lit un
  message par expéditeur (le plus récent), en lecture seule. Le résultat est gardé : ce
  que l'expéditeur propose et le site ou l'adresse annoncés, jamais l'adresse complète
  d'une demande.
- **Agir.** On coche les expéditeurs qui proposent la désinscription en un clic pour
  l'envoyer en lot, on fait visiter un lien, on envoie les mails d'un expéditeur au
  Purgatoire, on bloque. Au moment d'agir, le message de l'expéditeur est relu : la
  demande part vers l'adresse qu'il annonce à cet instant, avec les mêmes exigences que
  depuis le clic droit (voir « Se désinscrire »).
- **Suivi.** La date de chaque demande acceptée ou lien visité est gardée, et l'écran
  compte les messages reçus depuis : un expéditeur qui continue d'écrire se repère, et se
  bloque.

L'onglet Bloqués liste les expéditeurs bloqués, ce qui attend une confirmation, et le
journal.

## Écran Administration

Le bouton en haut à droite de la fenêtre ouvre l'écran Administration, commun à tous les
comptes : l'historique des actions et les réglages.

**Historique.** Chaque écriture dans une boîte et chaque demande envoyée à un site y laisse
une ligne : mise à la corbeille (Gmail compris), corbeille vidée, mise en indésirables,
indésirables vidés, messages d'expéditeurs bloqués déplacés, désinscription demandée, lien
de désinscription visité, expéditeur bloqué ou débloqué, message signalé à Signal Spam. Une ligne dit quand, dans quel
compte, combien de messages et de quelle taille, ce que cela a donné (fait, partiel,
échec, avec la raison) et qui l'a lancée (la personne, ou l'application après une
synchro). En tête, la place libérée par les suppressions définitives.

- Ce qui est gardé : pour une suppression, un nombre et une taille, jamais d'objet de
  message ; pour une désinscription, un blocage ou un signalement, l'adresse de
  l'expéditeur ; jamais l'adresse d'un site, ni l'objet ou le contenu d'un message.
- Rien n'est noté quand rien n'a été tenté (nombre confirmé dépassé, compte occupé).
- Le journal est un fichier du dossier de données (`historique.jsonl`, lisible par son
  seul propriétaire), une action par ligne. Il ne sort pas de la machine.
- Il commence avec cette version ; le journal des blocages d'avant y est recopié une fois.
- Conservation réglable (3 mois, 1 an par défaut, ou toujours), et 5 000 lignes au plus
  dans tous les cas. Supprimer un compte efface ses lignes.
- L'historique ne se modifie pas depuis l'écran.

**Réglages.** Chaque changement s'applique et s'enregistre aussitôt (registre des comptes).
Une valeur hors des choix proposés, par exemple dans un registre retouché à la main, vaut
son défaut.

| Réglage | Choix | Défaut |
|---|---|---|
| Synchro automatique | activée ou non ; toutes les 30 min, 1 h, 3 h, 12 h | activée, 1 h |
| Expéditeurs bloqués : accord demandé au-delà de | 10, 25, 50, 100 messages | 100 |
| Newsletters : expéditeurs analysés | 50, 100, 200 | 100 |
| Historique : conservation | 3 mois, 1 an, toujours | 1 an |
| Thème | automatique (celui du système), clair, sombre | automatique |
| Mode daltonien | oui ou non | non |
| Langue | français, anglais | celle du système |

Les réglages portent aussi le compte Signal Spam (voir « Signalement à Signal Spam »).

Le seuil des expéditeurs bloqués se baisse, il ne se monte pas au-delà de 100. Aucun
réglage ne coupe une confirmation ni une vérification faite avant d'écrire dans une boîte.

Le mode daltonien remplace les teintes de la carte par la palette d'Okabe et Ito, faite
pour rester distincte sans la perception du rouge et du vert, et donne aux blocs voisins
des teintes différentes ; les messages d'état passent du vert et du rouge au bleu et à
l'orange. Les textes disent toujours ce que la couleur signale.

## Autres messageries IMAP (Orange, Free, Infomaniak...)

Troisième type de compte, « Autre messagerie », à côté de Gmail et d'Outlook. La boîte se
lit dossier par dossier, avec le même moteur que les boîtes Outlook ; seule la connexion
change : identifiant et mot de passe de la boîte, sur le serveur IMAP du fournisseur.

**La lecture marche partout, l'écriture seulement quand le serveur s'y prête.**
Connexion, contrôle de la boîte, synchro, carte, liste des dossiers, aperçu d'un message,
recherche (rapide et dans le texte) et Purgatoire sont offerts à toute boîte IMAP.

Les actions qui modifient la boîte (corbeille, courrier indésirable, vidages,
désinscription, expéditeurs bloqués, écran Newsletters) ne s'ouvrent que si le serveur
remplit trois conditions, sans rien supposer :

- il désigne lui-même sa corbeille : un dossier sélectionnable d'attribut `\Trash` ;
- il sait déplacer des messages (`MOVE`) ;
- il sait supprimer des messages précis (`UIDPLUS`).

C'est le cas de Free (contrôlé sur une vraie boîte : `SPECIAL-USE`, `MOVE`, `UIDPLUS`,
dossiers `Trash`, `Junk`, `Sent`, `Drafts` désignés). Un rôle déduit du nom d'un dossier
ne suffit jamais : un serveur qui range sa corbeille dans `INBOX/TRASH` sans l'attribut
reste en lecture seule. Le courrier indésirable demande en plus un dossier d'attribut
`\Junk` (sinon ces actions répondent `indesirables_absent`, le reste marche).

Comment cela se décide :

- le contrôle de la boîte annonce ce que le serveur permet, sans rien ouvrir ;
- chaque synchro le constate (`OptionsDossiers.Inventaire`, `generique.EcrituresPossibles`)
  et le note au registre (`Compte.Ecritures`) : les actions s'ouvrent après la première
  synchro, et se referment si le serveur ne désigne plus sa corbeille. Un compte déjà
  enregistré avant cette version s'ouvre donc à sa prochaine synchro ;
- changer le serveur ou le port d'un compte referme les écritures jusqu'à la synchro
  suivante ;
- le serveur garde le dernier mot à chaque écriture : la corbeille et les indésirables
  sont relus sur le serveur (attributs `\Trash` et `\Junk`), les capacités aussi, et
  chaque message est vérifié (UIDVALIDITY, date de réception) avant d'être déplacé ou
  supprimé. Le drapeau du registre n'ouvre que l'interface.

Tant que les écritures ne sont pas ouvertes, le verrou est triple : les fonctions
d'écriture refusent le compte avant toute autre chose (code `imap_lecture_seule`, sans
arrêter la synchro, sans rien noter à l'historique) ; les options de session portent
`LectureSeule`, que le seul point d'entrée des écritures (`sessionDossiers`, paquet
`synchro`) refuse avant d'ouvrir une connexion ; les sessions de lecture (synchro,
aperçu, recherche) portent toujours ce verrou, écritures ouvertes ou non.

Les écritures d'une boîte IMAP passent par le même moteur que celles d'Outlook, avec les
mêmes confirmations et le même historique. Les textes ne promettent rien que le serveur
n'ait dit : pas de « 30 jours » pour la corbeille, dont la durée dépend du fournisseur.
Un rôle que le serveur désigne n'est jamais deviné pour un autre dossier : à côté d'une
corbeille désignée, un dossier seulement nommé « Trash » reste un dossier ordinaire.

Reste à faire : les serveurs qui ne désignent pas leur corbeille (Orange, d'après sa
documentation ; pas encore contrôlé sur une vraie boîte). Il faudra un écran où la
personne confirme elle-même le dossier corbeille et le dossier indésirables.

### Serveurs

| Fournisseur | Serveur | Adresses reconnues |
|---|---|---|
| Orange | `imap.orange.fr:993` | `@orange.fr`, `@wanadoo.fr` |
| Free | `imap.free.fr:993` | `@free.fr` |
| Infomaniak | `mail.infomaniak.com:993` | `@ik.me`, `@ikmail.com`, `@etik.com` |
| Autre serveur | saisi à la main | toutes |

Le fournisseur est proposé d'après l'adresse saisie, tant que la personne n'en a pas
choisi un elle-même. Toujours en TLS implicite, certificat vérifié : ni connexion en
clair, ni STARTTLS. Les serveurs de Gmail et d'Outlook sont refusés ici (ils ont leur
propre type de compte : une boîte Gmail lue dossier par dossier compterait chaque message
plusieurs fois, et Outlook refuse les mots de passe).

### Mot de passe

C'est celui de la boîte, ces fournisseurs n'ayant pas tous de mot de passe d'application.

- Il est pris tel quel, espaces et accents compris (ceux d'un mot de passe d'application
  Gmail sont retirés). `AUTHENTICATE PLAIN` quand le serveur l'annonce ; sinon `LOGIN`,
  entre guillemets pour de l'ASCII simple, en littéraux pour le reste.
- Il ne part que vers le serveur du compte. Un compte IMAP ne passe jamais par le chemin
  Gmail (qui l'enverrait à Gmail) ni par l'échange de jeton Microsoft, et un mot de passe
  sans serveur désigné est refusé au lieu de viser un serveur par défaut.
- Il est rangé comme le mot de passe d'application d'un compte Gmail : coffre du système,
  ou fichier `secrets/<id>.secret` (mode 0600) dans le dossier de données quand il n'y a
  pas de coffre, ce qui est le cas dans le conteneur. **Le dossier `/config` contient donc
  le mot de passe de la boîte : il ne doit être ni copié ni partagé.**
- Ni le mot de passe ni la réponse SASL n'apparaissent dans une erreur ou dans le
  journal, même si le serveur les recopie dans son refus.
- Un mot de passe refusé n'est essayé qu'une fois par demande. La synchro automatique ne
  relance plus le compte tant que le mot de passe n'a pas été changé (menu du compte) ou
  qu'une synchro n'a pas réussi : des refus répétés peuvent faire bloquer la boîte.

### Contrôle de la boîte

Avant d'enregistrer le compte, « Contrôler la boîte » ouvre une session en lecture seule
(ni `SELECT` ni lecture de message) et montre :

- chaque dossier, son rôle et son nombre de messages. Le rôle vient de l'attribut
  special-use du serveur (RFC 6154) quand il y en a un (« désigné par le serveur ») ;
  sinon du nom du dossier (« d'après son nom »), au premier niveau et juste sous la boîte
  de réception (`INBOX/TRASH` chez Orange, `INBOX.Sent` ailleurs). Chez Orange, `OUTBOX`
  est pris pour le dossier des messages envoyés ;
- ce que le serveur sait faire : déplacer des messages (`MOVE`), supprimer des messages
  précis (`UIDPLUS`), désigner sa corbeille et ses indésirables ;
- en détails techniques : la ligne d'accueil du serveur, ses capacités, les attributs de
  chaque dossier.

Le contrôle conclut par ce qui sera proposé : les actions (le serveur désigne sa
corbeille et sait déplacer et supprimer) ou la lecture seule. Un rôle déduit du nom sert
à présenter la boîte (rangement reçus ou envoyés, ordre des dossiers), jamais à y
écrire. Le même diagnostic va au journal (`purgatorius.log`), où seuls les dossiers reconnus sont nommés.

## Gmail : ce que le fork ajoute

Une boîte Gmail est synchronisée comme dans le projet d'origine : un seul dossier, « Tous
les messages », où chaque message porte ses libellés et sa catégorie. Le cache range un
message sous son numéro (UID) dans ce dossier. Les fonctions du fork qui ne font que lire
la boîte s'appuient sur ce même dossier :

- **Aperçu d'un message** : sous le bouton « Ouvrir dans Gmail », le bouton « Afficher
  le message », comme pour Outlook (texte seul, liste des pièces jointes, rien de
  téléchargé ni de marqué comme lu).
- **Recherche dans le texte des mails** : le bouton « Chercher aussi dans le texte des
  mails ». Gmail cherche lui-même dans « Tous les messages » ; il cherche par mots
  entiers, là où la recherche rapide trouve aussi un morceau de mot.
- **Se désinscrire** et **écran Newsletters** : les en-têtes de désinscription sont lus
  dans le message reçu le plus récent de chaque expéditeur ; la demande part au site de
  l'expéditeur, avec les mêmes garde-fous que pour Outlook.
- **Signalement à Signal Spam** : le message est lu en entier, puis envoyé au service.
- **Liste des libellés** : dans la colonne de gauche, à la place qu'occupe la liste des
  dossiers d'une boîte Outlook. Boîte de réception, messages envoyés, brouillons, suivis,
  importants, puis les libellés de l'utilisateur par nom, et « Sans libellé » pour les
  messages archivés sans libellé. Chaque ligne donne ce que la carte en montre. Un clic
  ne garde que les messages du libellé, dans la carte, la liste, la recherche et les
  envois au Purgatoire ; le fil d'Ariane le dit (« Libellé : Travail ») et porte une
  croix pour retirer le filtre.
- **Spam et corbeille** : deux lignes en bas de la liste des libellés, avec leur nombre
  de messages. Gmail ne les range pas dans « Tous les messages » : ils ont leur propre
  carte, à part de celle du compte (fil d'Ariane « Spam et corbeille », puis « Spam » ou
  « Corbeille »). On y affiche un message, on y cherche (recherche rapide et dans le
  texte) et on y signale à Signal Spam. Rien n'en part au Purgatoire : ni bouton, ni
  glisser, ni raccourci. Un clic sur un libellé, sur « Tous les messages » ou sur la
  croix du fil ramène à la carte du compte.
- **Vider le spam, vider la corbeille** : un bouton sur leur ligne. La carte entre
  d'abord dans le dossier, puis la fenêtre des boîtes à dossiers montre le nombre de
  messages, leur taille et les expéditeurs les plus présents. La suppression est
  définitive ; elle ne part qu'avec le nombre affiché et ne porte que sur ce que la
  dernière synchronisation a vu.
- **Mettre en spam** : clic droit sur un message ou bouton « Actions » de la sélection,
  avec confirmation du nombre. Le message quitte « Tous les messages » pour le spam, où
  Gmail le garde 30 jours. Proposé aussi à la suite d'un signalement à Signal Spam.
- **Expéditeurs bloqués** : comme pour Outlook. La liste est tenue par Purgatorius ;
  après chaque synchronisation réussie, les messages de ces expéditeurs arrivés dans
  la boîte de réception (libellé `\Inbox`) depuis leur blocage partent au spam, sans
  confirmation jusqu'au plafond réglé. L'écran Newsletters a son onglet « Bloqués ».

Comment c'est fait :

- La session s'ouvre avec le mot de passe d'application du compte, qui ne part que vers
  le serveur de Gmail, et le dossier est retrouvé par son attribut `\All` : son nom
  dépend de la langue du compte et n'est écrit nulle part. S'il est masqué en IMAP dans
  les réglages de Gmail, l'erreur le dit, comme pour la synchro.
- Le dossier est ouvert par `EXAMINE` (lecture seule), le contenu demandé par
  `BODY.PEEK` : rien n'est marqué comme lu. Ni la boîte de réception, ni le spam, ni la
  corbeille ne sont ouverts.
- Avant de lire, la numérotation du dossier est comparée à celle de la dernière synchro :
  si elle a changé, rien n'est lu et l'interface demande de synchroniser.
- Rien ne change dans le cache d'un compte Gmail existant : pas de nouvelle table, pas
  de nouvelle synchro à faire. Revenir à une version précédente ne demande rien non plus.
- Les libellés sont ceux que la synchro d'origine range déjà pour chaque message : la
  liste et le filtre se lisent dans le cache, sans connexion. Le filtre est un filtre
  global de plus (`cache.Mots.Libelle`), porté par toutes les demandes avec la
  recherche : la carte, la liste, le détail, les totaux et l'envoi d'un bloc au
  Purgatoire comptent donc les mêmes messages. Un bloc envoyé sous un libellé n'emporte
  que ses messages de ce libellé, et l'envoi est refusé si le nombre affiché n'est plus
  le bon.
- Un message qui porte deux libellés compte sous les deux, comme dans Gmail : les
  nombres de la liste ne s'additionnent pas, et la liste le dit. C'est pourquoi le
  libellé est un filtre et non un axe de la carte, où chaque message ne peut être que
  dans un bloc.
- « Sans libellé » : ni libellé de l'utilisateur, ni boîte de réception, ni messages
  envoyés, ni brouillons. « Suivi » et « Important » marquent un message sans le ranger.
- Le spam et la corbeille sont lus comme une petite boîte à dossiers à part, la « vue »
  du compte : elle n'est enregistrée nulle part, son identifiant est celui du compte
  suivi de `-rebut`, et elle a son propre cache (`cache/comptes/<id>-rebut/`). La synchro
  d'origine et le cache du compte ne changent donc pas, et tout ce qui lit une boîte à
  dossiers (carte, liste, aperçu, recherche, signalement) s'y applique tel quel.
- La vue ne lit que les deux dossiers que le serveur désigne lui-même par `\Junk` et
  `\Trash` : jamais un dossier reconnu à son nom, qui dépend de la langue du compte et
  qu'un libellé de l'utilisateur peut porter aussi. Si Gmail n'en montre aucun en IMAP,
  l'interface dit où le régler dans Gmail (Paramètres, Libellés, « Afficher en IMAP »).
- Sa session s'ouvre comme celle de la synchro du compte (`LOGIN`, mot de passe
  d'application), vers le serveur de Gmail seulement, et ses dossiers par `EXAMINE`.
- Elle est synchronisée à la suite de chaque synchro réussie du compte, et après une mise
  à la corbeille depuis le Purgatoire. Un échec de sa synchro ne touche pas le compte.
- La vue n'est pas un compte : ce qui gère les comptes (compte actif, renommage, mot de
  passe, suppression) ne la connaît pas, et ce qui écrit dans une boîte la refuse avant
  toute connexion, à l'exception de ses deux vidages (voir plus bas). Elle est supprimée
  avec son compte, données comprises, et ce qui y est fait (un signalement, un vidage)
  est noté à l'historique du compte.
- Revenir à une version précédente ne demande rien : elle ne connaît pas le dossier de
  la vue et le laisse en place, sans le lire.

Comment les écritures sont faites :

- La mise en spam est le déplacement vérifié de la mise à la corbeille d'origine
  (`synchro/corbeille.go`), vers une autre destination : le dossier que le serveur
  désigne par `\Junk`, jamais un dossier reconnu à son nom. Mêmes contrôles : numérotation
  de la boîte, chaque message reconnu par son `X-GM-MSGID` avant le premier déplacement,
  lots rejoués puis coupés sur un refus. Les messages partis sortent aussitôt du cache.
- Les vidages se font dans la vue, par les vidages des boîtes à dossiers (drapeau
  `\Deleted` puis `UID EXPUNGE` sur les seuls messages vérifiés), dans le seul dossier
  que le serveur désigne par `\Junk` ou `\Trash`. Ce sont les deux seules écritures
  ouvertes à la vue : toute autre y est refusée avant toute connexion.
- Après une écriture dans le compte (corbeille du Purgatoire, mise en spam), la vue est
  relue : les nombres des lignes « Spam » et « Corbeille » suivent.
- La mise à la corbeille passe toujours par le Purgatoire, comme dans le projet
  d'origine.

Limites :

- Le spam et la corbeille ont leur carte à part : la carte du compte ne les compte pas,
  et une recherche faite dans l'une ne cherche pas dans l'autre.
- Leurs nombres, dans la liste des libellés, sont ceux de leur dernière synchronisation
  et ne suivent pas les filtres de la carte du compte.
- Avant la première synchronisation qui suit la mise à jour, les deux lignes sont là
  sans nombre (« pas encore lu »).
- Un libellé vide n'est pas dans la liste : elle ne connaît les libellés que par les
  messages qui les portent.
- Aperçu, recherche dans le texte, désinscription, Newsletters et signalement : vérifiés
  ici sur une fausse boîte Gmail (tests automatiques et parcours dans un vrai
  navigateur), puis essayés sur une vraie boîte avec la version d'essai 1. La liste des
  libellés, le spam et la corbeille ont été vus sur cette boîte avec la version
  d'essai 3 (libellés et corbeille comptés, aperçu d'un message).
- La mise en spam d'un message, le vidage du spam, le vidage de la corbeille et le
  blocage d'un expéditeur ont été essayés sur cette boîte avec la version d'essai 4,
  après l'avoir été sur la fausse boîte. Le déplacement automatique des messages d'un
  expéditeur bloqué, après une synchronisation, n'a été suivi que sur la fausse boîte.

## Signalement à Signal Spam

[Signal Spam](https://www.signal-spam.fr) est la plateforme française de signalement des
courriers indésirables et frauduleux (hameçonnage compris). Un clic droit sur un message,
ou le bouton Actions d'une sélection, propose « Signaler à Signal Spam », pour toute
boîte : Outlook, Hotmail, Live, Gmail et les autres messageries IMAP, même en lecture
seule (signaler ne fait que lire la boîte).

Pourquoi Signal Spam : IMAP n'a aucune commande pour signaler un message à son
fournisseur. Le bouton « Signaler » d'Outlook.com n'existe que dans l'interface de
Microsoft ; le transférer par mail demanderait à l'application le droit d'envoyer des
mails depuis la boîte. Signal Spam reçoit le message par une simple demande HTTPS.

### Compte Signal Spam

Il faut un compte (gratuit) sur leur site. Son identifiant et son mot de passe se
saisissent une fois, dans Administration, Réglages, « Signal Spam ».

- Ils sont présentés au service avant d'être enregistrés. Refusés : rien n'est gardé.
  Service injoignable, ou qui ne sait pas répondre à ce contrôle : ils sont enregistrés
  sans être dits vérifiés, et le premier signalement dira s'ils conviennent.
- L'identifiant va au registre des comptes, le mot de passe au coffre (dans le conteneur :
  `secrets/signalspam.secret`, mode 0600, **dans `/config`, qui ne doit être ni copié ni
  partagé**). Il est rangé sous une clé à lui, jamais sous l'adresse d'une boîte.
- Le mot de passe ne revient jamais à l'écran. « Tester » le représente au service,
  « Oublier ces identifiants » l'efface avec l'identifiant.

### Ce qui part, et où

- Le message **en entier**, tel que la boîte le garde : en-têtes, texte, pièces jointes.
  C'est ce que le service analyse ; un transfert perdrait les en-têtes. La fenêtre de
  confirmation le dit, et montre l'expéditeur, l'objet et la taille de chaque message.
- Avec l'identifiant et le mot de passe Signal Spam (authentification HTTP Basic).
- Vers une seule adresse, écrite dans le code : `https://www.signal-spam.fr/api/signaler`.
  Elle n'est pas réglable (un réglage permettrait d'envoyer le mot de passe et les
  messages ailleurs). HTTPS, certificat vérifié, TLS 1.2 au moins ; une redirection n'est
  jamais suivie.
- Rien d'autre ne sort : ni les mots de passe des boîtes, ni le reste de la boîte.

Le format de la demande est celui du module Thunderbird officiel de Signal Spam (lu dans
sa version 4.1.0, 2021) : `POST`, formulaire `dossier` (1 : le message était au courrier
indésirable, 2 : ailleurs) et `message` (le message brut en base64) ; `202` vaut
acceptation, `401` identifiants refusés. Le contrôle des identifiants est une requête
`OPTIONS` sur la même adresse. L'application se présente sous son nom
(`Purgatorius/<version>`). Signal Spam ne documente pas cette interface pour d'autres
logiciels : elle peut changer sans prévenir.

### Déroulement

1. La fenêtre de confirmation, d'après le cache, sans contacter ni la boîte ni le
   service. 20 messages au plus par confirmation, 20 Mo au plus par message.
2. À la confirmation, le nombre confirmé est comparé au cache : s'il ne correspond plus,
   rien ne part.
3. Une session en lecture seule dans la boîte (`EXAMINE`, `BODY.PEEK` : le message n'est
   pas marqué comme lu). Chaque message est vérifié comme avant une écriture
   (numérotation du dossier, date de réception) : ce qui part doit être le message
   affiché, pas un autre qui aurait pris son numéro. Un message qui n'est plus le même,
   qui a disparu ou que le serveur refuse de donner n'est pas envoyé.
4. Chaque message lu part aussitôt au service, puis est oublié : un seul message en
   mémoire à la fois, rien sur le disque.
5. Identifiants refusés, service injoignable ou en panne : le signalement s'arrête au
   premier message, les suivants ne sont pas tentés (pas de refus en rafale). Un message
   refusé pour lui-même (réponses 400, 413, 422) n'arrête pas les suivants.
6. La fenêtre dit ce que le service a accepté et pourquoi le reste n'est pas parti.
   L'historique note l'expéditeur de chaque message envoyé, accepté ou non.

Un seul signalement à la fois par compte. Le journal de l'application ne contient ni
adresse, ni objet, ni contenu.

### Suites

Pour une boîte où l'application peut écrire, deux cases dans la fenêtre de confirmation :

- « Mettre ensuite au courrier indésirable ce que Signal Spam a accepté », cochée. Le
  déplacement passe par le chemin habituel, avec ses vérifications.
- « Bloquer aussi l'expéditeur », **non cochée**. Un message frauduleux imite souvent
  l'adresse d'un organisme réel : la bloquer enverrait aussi ses vrais mails au courrier
  indésirable.

Rien de cela pour une boîte en lecture seule.

### Limites

- Le signalement va à Signal Spam, pas au fournisseur de la boîte (Microsoft, Free,
  Orange). Signal Spam ne distingue pas spam et hameçonnage à l'envoi : il qualifie
  lui-même le message.
- La personne retrouve ses signalements dans son espace sur le site de Signal Spam ;
  l'application ne les relit pas.

## Carte ou liste

Au-dessus de la carte, à droite du champ de recherche, un sélecteur « Carte / Liste »
(sur téléphone, il est dans la barre du haut). La carte reste la vue par défaut ; le
choix est gardé dans le navigateur.

La vue Liste montre les mêmes blocs, une ligne par bloc, du plus gros au plus petit
(`ListeBlocs.vue`) : nom, part du niveau, taille et nombre de messages. Elle sert
surtout aux blocs que la carte rend trop petits pour porter leur nom, et qu'elle
regroupe ; la liste, elle, les montre tous, par tranches de 200.

Les gestes sont ceux de la carte : un clic choisit le bloc (le panneau de droite le
décrit), un double-clic ou la flèche en bout de ligne y entre, Maj+clic ou Ctrl+clic
(Cmd sur Mac) en choisit plusieurs, Ctrl+Suppr envoie la sélection au Purgatoire, Échap
ou un clic à côté des lignes ne choisit plus rien. Au niveau des messages et dans la
revue du Purgatoire, le sélecteur n'est pas proposé : ces écrans sont déjà des listes.

Le sélecteur est à côté de la recherche, et non dans la barre du haut, parce que
celle-ci n'a pas la place dans une fenêtre de 900 px ; il passe sous la recherche quand
la colonne est trop étroite.

## Colonne de gauche

Les sections Surface, Boîte, Lecture et Regrouper par se replient d'un clic sur leur titre,
comme la liste des dossiers ; le choix est gardé d'une ouverture à l'autre. Une section
repliée affiche son réglage en cours à côté de son titre (« Lecture : Non lus »), pour
qu'un filtre actif ne passe pas inaperçu.

## Connexion Microsoft

Outlook.com refuse les mots de passe en IMAP depuis septembre 2024 : la connexion passe
par OAuth 2.0. Le mot de passe du compte n'est jamais saisi dans Purgatorius.

1. Dans Outlook.com, activer IMAP, coupé par défaut : Paramètres, Courrier, Transfert et
   IMAP, puis « Laisser les appareils et applications utiliser IMAP ».
2. Dans Purgatorius : Ajouter un compte, Outlook, Hotmail, Live, saisir l'adresse, puis
   « Se connecter avec Microsoft ».
3. Ouvrir la page indiquée sur un téléphone ou un ordinateur, y saisir le code affiché,
   se connecter avec le compte de la boîte.

Si Microsoft refuse le code à l'identifiant d'application, l'écran bascule sur un autre
mode : une page de connexion à ouvrir, puis l'adresse de la page d'arrivée
(`https://localhost/?code=...`) à recopier dans Purgatorius.

Seul le jeton de rafraichissement est gardé, au même endroit que les mots de passe
d'application des comptes Gmail (trousseau du système, ou fichier lisible par le seul
utilisateur quand il n'y en a pas, ce qui est le cas dans l'image Docker).

### Identifiant d'application

Microsoft identifie l'application qui demande la connexion par un identifiant
(« ID d'application (client) »). Ce n'est pas un secret, mais il appartient à qui l'a
enregistré : le code n'en emprunte aucun. Il vient de l'un de ces deux endroits :

- `ClientIDParDefaut`, dans `internal/microsoft/oauth.go` : l'identifiant enregistré pour
  ce fork, fourni avec le code. Sur la page de connexion de Microsoft, l'application
  s'appelle « Purgatorius Web » ;
- la variable `PURGATORIUS_MS_CLIENT_ID`, qui le remplace : pour qui construit sa propre
  image ou préfère son propre identifiant.

Un code construit sans identifiant (valeur vide) et sans cette variable n'envoie rien à
Microsoft : l'ajout d'une boîte Outlook, Hotmail ou Live l'explique (« Aucun identifiant
d'application Microsoft n'est réglé sur ce serveur »), et une boîte déjà reliée le dit à
sa synchro. Gmail et les autres messageries ne sont pas concernés.

Changer d'identifiant oblige à relier de nouveau les boîtes Outlook : un jeton gardé ne
vaut que pour l'application qui l'a obtenu. La carte et le Purgatoire sont conservés.

| Variable | Rôle | Défaut |
|---|---|---|
| `PURGATORIUS_MS_CLIENT_ID` | identifiant d'application | celui fourni avec le code |
| `PURGATORIUS_MS_TENANT` | locataire | `common` |
| `PURGATORIUS_MS_REDIRECT` | adresse de retour du mode « adresse collée » | `https://localhost` |

Enregistrer son identifiant (gratuit ; il faut un annuaire Microsoft Entra, qu'un compte
Azure gratuit fournit) :

1. Sur `https://entra.microsoft.com` : Identité, Applications, Inscriptions
   d'applications, « Nouvelle inscription ».
2. Types de comptes pris en charge : annuaires d'organisation et comptes Microsoft
   personnels. Pas d'URI de redirection à cette étape.
3. Copier l'« ID d'application (client) » de la page qui s'ouvre.
4. Authentification : « Autoriser les flux de clients publics » sur Oui (la connexion
   par code ne marche qu'ainsi).
5. API autorisées : Microsoft Graph, autorisations déléguées, `IMAP.AccessAsUser.All` et
   `offline_access`.
6. Facultatif, pour le mode « adresse collée » qui sert de repli : Authentification,
   « Ajouter une plateforme », « Applications mobiles et de bureau », URI de redirection
   `https://localhost`.

Aucun secret client n'est à créer : l'application est un « client public ».

## Docker (Unraid, NAS)

L'image repose sur [jlesage/baseimage-gui](https://github.com/jlesage/docker-baseimage-gui) :
l'application tourne dans un bureau web, servi par le port 5800 du conteneur.

```bash
docker build -t purgatorius .

docker run -d --name purgatorius \
  -p 5811:5800 \
  -v /mnt/user/appdata/purgatorius/config:/config \
  -e USER_ID=99 -e GROUP_ID=100 -e TZ=Europe/Paris \
  -e KEEP_APP_RUNNING=1 \
  -e SECURE_CONNECTION=1 \
  -e WEB_AUTHENTICATION=1 \
  -e WEB_AUTHENTICATION_USERNAME=admin \
  -e WEB_AUTHENTICATION_PASSWORD='a-changer' \
  --shm-size 1g --restart unless-stopped \
  purgatorius
```

Puis `https://ADRESSE-DU-SERVEUR:5811` (5811 est un exemple : tout port libre du serveur
convient).

- L'interface web donne la main sur l'application, donc sur la corbeille des boîtes
  connectées : garder la page de connexion (`WEB_AUTHENTICATION`).
- La page de connexion exige une liaison chiffrée (`SECURE_CONNECTION=1`) : en HTTP
  simple, elle s'affiche mais refuse la saisie. Le certificat est auto-signé : le
  navigateur affiche un avertissement à accepter une fois.
- Presse-papiers : ce que l'application copie (un lien de désinscription, l'adresse de
  connexion Microsoft) est dans le presse-papiers du conteneur. D'après la documentation
  de l'image de base, il n'est recopié automatiquement dans celui de la machine qu'avec un
  navigateur Chromium (Chrome, Edge) en `https` ; avec les autres, il se lit dans la zone
  « Clipboard » du panneau latéral de l'interface web (poignée au milieu du bord gauche).
  Vérifié ici : l'application dépose bien le texte dans le presse-papiers du bureau. Non
  vérifié : la suite du trajet, qui n'a pas fonctionné lors d'un essai avec Firefox. La
  version web (ci-dessous) n'a pas cette limite : la page copie dans le presse-papiers
  de l'appareil.
- Hors du réseau local, passer par un VPN ou par un proxy inverse avec un vrai
  certificat. Derrière un proxy inverse qui chiffre lui-même, remplacer
  `SECURE_CONNECTION=1` par `WEB_AUTHENTICATION_ALLOW_INSECURE=1`.
- Mise à jour : reconstruire l'image, puis recréer le conteneur avec la même commande.
  Le dossier `/config` garde les comptes, le cache et le Purgatoire.
- Les données sont dans `/config/xdg/data/purgatorius` : comptes, cache, secrets, et le
  journal `purgatorius.log`.
- Le conteneur n'a pas de navigateur : les liens « Ouvrir » de l'application n'y ouvrent
  rien. Les adresses à ouvrir sont affichées en clair pour cette raison.
- Tests du dépôt pendant la construction : `docker build --build-arg VERIFIER=1 -t purgatorius .`

## Version web

Une seconde image sert l'application directement au navigateur, sans bureau à distance :
`purgatorius-web` (`cmd/purgatorius-web`, `Dockerfile.web`). Le moteur est celui de la
fenêtre, l'interface aussi ; seule change la liaison entre les deux, qui passe par un
petit serveur HTTPS (`internal/web`) au lieu de la fenêtre. Ce que cela change à l'usage :
copier et coller se font avec le presse-papiers de l'appareil, les liens s'ouvrent dans
un nouvel onglet, la page s'adapte à la fenêtre du navigateur et à l'écran d'un
téléphone (voir « Sur un téléphone »), plusieurs appareils peuvent être connectés en même
temps, et plusieurs personnes peuvent avoir chacune leur espace (voir « Plusieurs
personnes »).

```bash
docker build -f Dockerfile.web -t purgatorius-web .

docker run -d --name purgatorius-web \
  -p 8443:8443 \
  -v /mnt/user/appdata/purgatorius/config-web:/config \
  --user 99:100 -e TZ=Europe/Paris \
  -e PURGATORIUS_USER=admin \
  -e PURGATORIUS_PASSWORD='a-changer-8-caracteres-au-moins' \
  --restart unless-stopped \
  purgatorius-web
```

Puis `https://ADRESSE-DU-SERVEUR:8443`. Les données de l'administrateur sont rangées
comme dans l'image du bureau web (`/config/xdg/data/purgatorius`) : une copie du dossier
`/config` de l'une sert à l'autre. Ne pas faire tourner les deux en même temps sur le
même dossier, ni sur deux copies du même dossier (chacune ferait sa synchro automatique
et appliquerait les expéditeurs bloqués de son côté).

### Plusieurs personnes

Le compte donné au conteneur (`PURGATORIUS_USER`) est l'administrateur. Dans
Administration, onglet Utilisateurs (lui seul le voit), il crée d'autres personnes avec
un identifiant et un mot de passe provisoire ; il peut leur redonner un mot de passe
provisoire, les désactiver ou les supprimer. Il n'y a pas d'inscription libre.

- **Première connexion.** Un mot de passe provisoire n'ouvre pas de session : la page de
  connexion demande d'abord à la personne d'en choisir un autre. Ensuite, chacun change
  le sien dans Administration, Réglages, Session (le mot de passe actuel est redemandé,
  les autres appareils de la personne sont déconnectés).
- **Chacun son espace.** Chaque personne a ses boîtes mail, ses mots de passe et jetons de
  messagerie, son cache, son historique, ses réglages, ses expéditeurs bloqués, son
  compte Signal Spam et sa synchro automatique. L'administrateur ne voit pas les boîtes
  des autres dans l'interface.
- **Comment c'est séparé.** Le serveur ne contient aucun moteur : il lance, pour chaque
  personne, un moteur dans un processus à part (le même binaire, argument `-moteur`),
  avec son propre dossier de données. Celui de l'administrateur reste
  `/config/xdg/data/purgatorius` (rien ne bouge pour une installation existante) ;
  celui d'une autre personne est `…/purgatorius/utilisateurs/<identifiant interne>/`.
  Une session ne peut joindre que le moteur de sa personne : rien, dans une demande, ne
  permet d'en désigner un autre. Les moteurs ne reçoivent pas le mot de passe de
  l'administrateur. Un moteur qui tombe est relancé à la demande suivante, sans toucher
  les autres.
- **Désactiver** une personne ferme ses sessions et arrête son moteur (plus de synchro
  automatique) ; ses données restent. **Supprimer** une personne efface son dossier sur
  le serveur (cache, mots de passe de messagerie enregistrés, historique, réglages),
  après avoir retapé son identifiant ; ses boîtes mail ne sont pas touchées. Si
  l'effacement échoue, la personne ne peut plus se connecter et l'effacement est retenté
  au démarrage suivant et à chaque affichage de la liste.
- **Le compte administrateur** vient du conteneur : il ne se supprime pas depuis
  l'interface, et son mot de passe se change en recréant le conteneur.

À savoir avant d'ouvrir un compte à quelqu'un :

- Les données de chacun sont sur le disque du serveur, mots de passe de messagerie
  compris (fichiers lisibles par le seul compte qui fait tourner le conteneur). La
  séparation vaut dans l'application ; elle ne protège pas d'une personne qui administre
  le serveur lui-même.
- Dix personnes au plus, en plus de l'administrateur. Chaque moteur occupe une douzaine
  de Mo de mémoire au repos (mesuré ici, sans boîte) et fait sa propre synchro
  automatique.
- Un dossier par personne suppose un système où `XDG_DATA_HOME` décide du dossier de
  données (Linux, donc l'image Docker). Ailleurs, le moteur d'une autre personne refuse
  de démarrer plutôt que de partager le dossier de l'administrateur.
- Pas dans cette version : une boîte partagée entre deux personnes, la double
  authentification, d'autres rôles qu'administrateur et utilisateur.

### Sur un téléphone

Sur un écran étroit (820 px de large au plus, ou un téléphone tenu couché), l'interface
passe en une colonne. Rien ne change côté serveur : mêmes fonctions, mêmes confirmations.
Une seule requête décide (`frontend/src/ecran.js`) ; elle pose `data-etroit` sur la
racine du document, que lisent les feuilles de style (`frontend/src/etroit.css` pour ce
qui vaut partout, la feuille de chaque composant pour le reste), et tient à jour
`etroit`, que lisent les composants. La fenêtre de l'application de bureau ne descend
pas sous 900 px : elle n'est jamais concernée.

- **Colonne de gauche** : un tiroir, ouvert par le bouton Menu de la barre du haut. Il se
  referme par sa croix, par un appui à côté, ou quand on y choisit un compte, un dossier
  ou une fenêtre.
- **Carte** : toute la largeur. Un appui choisit un bloc, un second appui sur le même
  bloc y entre (pas de double appui). Une bande sous la carte décrit le bloc choisi, ou
  le niveau, et porte « Ouvrir », « Détail » et « Purgatoire ». L'infobulle du survol
  n'existe plus.
- **Vue Liste** : la même que sur ordinateur (voir « Carte ou liste »), à la taille du
  doigt, pour les blocs que la carte rend trop petits pour être visés. Un appui choisit
  le bloc, un second y entre.
- **Détail et bilan du Purgatoire** : le panneau de droite s'ouvre en plein écran, avec
  un bouton de retour.
- **Messages** : cases et boutons à la taille du doigt. Quand des lignes sont cochées,
  les actions passent dans une barre en bas (Purgatoire, et pour une boîte à dossiers
  Indésirable, Signaler, Plus). Chaque ligne d'une boîte à dossiers a un bouton « … » qui
  ouvre le menu du clic droit ; un appui long l'ouvre aussi. Android traduit lui-même
  l'appui long en clic droit ; une minuterie couvre les navigateurs qui ne le font pas.
  Le menu monte du bas de l'écran. Les lignes ne se glissent plus vers le Purgatoire.
- **Fenêtres** (actions, Signal Spam, vidages, Newsletters, Administration) : plein
  écran, boutons en bas sur toute la largeur.
- **Bouton Retour du téléphone** (`frontend/src/retour.js`) : il referme ce qui est
  ouvert, du plus récent au plus ancien (menu, fenêtre, détail, tiroir, revue du
  Purgatoire), puis remonte d'un niveau dans la carte. À la racine, sans rien d'ouvert,
  il quitte la page comme d'habitude. Une fenêtre dont l'opération est en cours refuse de
  se fermer : la page reste où elle est. Pour cela, une entrée est posée dans
  l'historique du navigateur chaque fois que quelque chose s'ouvre à la suite d'un
  appui, et retirée quand cela se referme autrement.
- **Raccourci sur l'écran d'accueil** : un manifeste (`frontend/public/manifeste.json`)
  et deux icônes donnent au raccourci son nom et son image.

Ce que l'écran étroit n'offre pas : choisir plusieurs blocs de la carte à la fois (Maj
ou Ctrl sur un ordinateur), et glisser des messages vers le Purgatoire. Balayer une
ligne pour la supprimer n'existe pas, volontairement.

### Publication (Community Applications d'Unraid)

Ce que le dépôt contient pour être publié :

- `templates/purgatorius-web.xml` : le modèle Docker qu'Unraid lit (image, port,
  dossier de données, nom et mot de passe de l'administrateur, identifiant
  d'application Microsoft en réglage avancé) ;
- `ca_profile.xml`, à la racine : la présentation du dépôt, exigée par les Community
  Applications ;
- `.github/workflows/image-web.yml` : GitHub construit l'image, l'essaie (refus de
  démarrer sans mot de passe, sonde de santé, page de connexion, moteur fermé sans
  session), puis la publie sur `ghcr.io/<propriétaire>/purgatorius-web`, sous le numéro
  de version et sous `latest`. Il se lance à la main (onglet Actions, « Image web »,
  « Run workflow », numéro de version) ou par une étiquette `web-v1.0.0` ;
- les **versions d'essai** : un numéro suivi de `-essai.N` (par exemple
  `1.0.3-essai.1`), lancé à la main depuis une branche de travail. L'image est
  construite et essayée de la même façon, puis publiée sous ce seul numéro : `latest`
  ne bouge pas, aucune page « Releases » n'est créée et le journal des versions n'a pas
  besoin d'entrée. Seul un serveur qui demande ce numéro la reçoit ;
- `CHANGELOG.md` : le journal des versions. Le flux refuse de publier une version qui
  n'y a pas son entrée (titre `## 1.2.3 (date)`), puis, l'image publiée, crée la page
  « Releases » de la version avec le texte de cette entrée et l'étiquette
  `web-v<version>` posée sur le commit qui a donné l'image
  (`scripts/notes-version.sh` lit l'entrée). Cette étiquette, posée par le flux
  lui-même, ne relance aucun flux. Republier un numéro déjà publié met à jour le texte
  de sa page, pas son étiquette : mieux vaut un nouveau numéro à chaque publication.
  Ne pas créer de « Release » à la main : une étiquette `web-v...` posée par une
  personne relance la publication de l'image, et une étiquette `v...` lance celle de
  l'application de bureau (`release.yml`, repris du projet d'origine) ;
- `.github/workflows/ci.yml`, repris du projet d'origine : à chaque envoi sur `main`,
  les tests et la compilation de l'application de bureau, pour Linux et Windows. La
  compilation pour macOS du projet d'origine en a été retirée : ce fork ne distribue
  pas l'application de bureau, et cette tâche restait en attente d'une machine macOS
  sans jamais démarrer. Ce flux ne touche pas à l'image Docker ;
- `UNRAID.md` : le mode d'emploi en anglais, pour qui installe depuis Unraid ;
- `PRIVACY.md` : confidentialité et conditions d'utilisation, en anglais et en français.
  Ses deux adresses se donnent à l'application enregistrée chez Microsoft
  (« Personnalisation et propriétés ») : sans elles, la page d'autorisation de Microsoft
  signale que l'éditeur n'a fourni aucun lien vers ses conditions.

L'image tourne sous le compte `99:100` (« nobody:users » d'Unraid), pas en root. Au
démarrage, le serveur vérifie qu'il peut écrire dans son dossier de données ; sinon il
s'arrête en disant sous quel compte il tourne et quoi faire (`chown -R 99:100` sur le
dossier monté). Le numéro de version donné à la construction s'affiche dans le journal du serveur et dans
Réglages, rubrique « À propos », avec le lien vers le code source : la licence AGPL veut
que toute personne qui utilise l'application à distance puisse l'obtenir. Les adresses
de cette rubrique sont dans `frontend/src/depot.js`.

Ce qui reste à la main, une fois : créer le dépôt public (en « fork » de l'original),
y autoriser les Issues (le modèle y renvoie pour l'assistance), lancer le flux, rendre
public le paquet `purgatorius-web` publié (sans quoi aucun autre serveur ne peut le
télécharger), puis soumettre le dépôt sur `https://ca.unraid.net/submit`.

### Gestionnaires de mots de passe

Le navigateur garde le mot de passe de la page de connexion de la version web. Les
champs où se saisit le mot de passe d'un autre service (mot de passe d'application
Gmail, mot de passe d'une boîte IMAP, compte Signal Spam) sont marqués pour qu'il ne l'y
remette pas (`autocomplete="new-password"`, et les attributs que lisent les extensions
courantes) ; le champ de l'adresse d'une boîte l'est aussi, pour ne pas recevoir
l'identifiant de connexion. Non vérifié ici avec un vrai gestionnaire : chaque navigateur
et chaque extension applique ses propres règles.

### Ce qui protège l'accès

La page donne la main sur la corbeille des boîtes connectées, la suppression définitive,
les demandes de désinscription et les signalements : rien n'est servi sans connexion.

- **Mot de passe obligatoire.** Sans `PURGATORIUS_USER` et `PURGATORIUS_PASSWORD` (8
  caractères au moins), le serveur refuse de démarrer. Il n'y a pas de mot de passe par
  défaut. Les mots de passe des autres personnes font aussi 8 caractères au moins ; le
  serveur n'en garde que l'empreinte (PBKDF2-HMAC-SHA256, 600 000 itérations, sel propre
  à chaque personne) dans `web/utilisateurs.json`, lisible par son seul propriétaire.
- **HTTPS seulement** (TLS 1.2 au moins). Au premier démarrage, le serveur se fabrique un
  certificat auto-signé, gardé avec les données (`web/certificat.pem`, `web/cle.pem`) et
  refait avant son expiration : le navigateur affiche un avertissement à accepter une
  fois (et une nouvelle fois quand le certificat est refait, tous les deux ans environ).
- **Essais limités.** Après 5 refus depuis un même poste, 30 secondes d'attente,
  doublées à chaque nouveau refus, jusqu'à 15 minutes ; pendant l'attente, aucun essai
  n'est examiné, même avec le bon mot de passe. Un essai est compté dès qu'il se
  présente, avant d'être examiné : des essais envoyés en même temps ne passent pas plus
  nombreux que des essais envoyés à la suite (les autres sont refusés aussitôt). Chaque
  refus est retenu avec le compte qu'il visait, et une connexion réussie n'efface que
  les refus de son poste sur son propre compte : se connecter à son compte ne rend pas
  d'essais sur celui d'un autre. Une seconde limite couvre des essais venus de nombreux
  postes : 20 refus retenus en 24 heures, tous postes confondus, puis la même attente
  qui double ; elle ne s'efface qu'avec le temps. La réponse est la même, et coûte le
  même calcul, que l'identifiant existe ou non, soit désactivé, ou que le mot de passe
  soit faux.
- **Session.** Après connexion, le navigateur reçoit un cookie qu'il ne renvoie qu'à ce
  serveur, en HTTPS, jamais à la demande d'un autre site, et que les scripts de la page
  ne peuvent pas lire. Le serveur n'en garde qu'une empreinte. Une session appartient à
  une personne, dure 30 jours après sa dernière utilisation et survit au redémarrage du
  conteneur ; elle tombe dès que la personne change de mot de passe, est désactivée ou
  supprimée (et, pour l'administrateur, dès que son identifiant ou son mot de passe
  change sur le conteneur). « Se déconnecter » est dans Administration, Réglages. Le
  fichier des sessions (`web/sessions.json`) ne garde ni mot de passe ni rien qui
  permette d'en essayer plus vite que l'empreinte elle-même : le sceau de chaque
  session porte sur cette empreinte (PBKDF2), pour l'administrateur comme pour les
  autres personnes.
- **Demandes d'un autre site refusées.** Un appel au moteur, un changement de mot de
  passe ou une action sur les personnes doit venir de la page elle-même : un site ouvert
  dans le même navigateur ne peut rien déclencher, même si la session est ouverte.
- **Gestion des personnes réservée à l'administrateur**, vérifiée par le serveur à chaque
  demande (et non par le seul affichage de l'onglet).
- **Seules les fonctions de l'interface sont joignables** (`app.MethodesInterface`, la
  liste exacte des méthodes que la fenêtre lie ; un test échoue si elle s'en écarte).
- **Rien d'extérieur dans la page.** Scripts, styles et polices viennent du serveur ; la
  page ne peut ni charger autre chose ni s'afficher dans un cadre.

Le journal du conteneur (`docker logs`) note les connexions ouvertes et refusées avec
l'adresse du poste, la création et le retrait des personnes sous leur identifiant
interne, et ce que chaque moteur écrit, précédé de cet identifiant ; jamais un
identifiant de connexion ni un mot de passe. Chaque moteur tient aussi son propre
`purgatorius.log` dans son dossier.

### Relecture de sécurité

Avant la soumission aux Community Applications, le code de la version web a été relu
pour sa sécurité : failles connues des dépendances (`npm audit`, `govulncheck` sur le
binaire), serveur web, traitement du contenu des messages, rangement des secrets, image
et flux de publication. La version 1.0.1 corrige ce que la relecture a trouvé dans la
1.0.0 :

- **Go périmé dans l'image.** L'image était construite avec la version de Go écrite
  dans `go.mod` (1.27.0), à laquelle manquaient les corrections de sécurité parues
  depuis dans la bibliothèque standard (serveur HTTP, TLS, certificats). `Dockerfile` et
  `Dockerfile.web` reprennent maintenant Go de l'image officielle `golang`, au dernier
  correctif de la série que `go.mod` demande ; le flux de publication reprend les
  images de base à chaque construction (`--pull`). `go.mod` demande Go 1.27.5 au moins,
  et `golang.org/x/net` est à jour. Une image publiée ne se met pas à jour seule : il
  faut publier une nouvelle version pour qu'elle reçoive les corrections suivantes.
- **Limite des essais contournable.** Des essais envoyés en même temps étaient tous
  examinés (60 sur 60, pour 5 permis), le compteur n'étant mis à jour qu'après
  l'examen ; et une connexion réussie remettait tous les compteurs à zéro, même ceux
  d'un autre compte (une personne invitée pouvait essayer sans fin des mots de passe
  sur le compte de l'administrateur). Voir « Essais limités » ci-dessus pour la règle
  actuelle.
- **Sceau de l'administrateur.** Dans le fichier des sessions, il était calculé sur son
  mot de passe lui-même : une copie du fichier permettait d'essayer des mots de passe
  bien plus vite que l'empreinte ne le veut. Il porte maintenant sur l'empreinte. Les
  sessions ouvertes sous la 1.0.0 sont gardées, et l'ancien sceau disparaît du fichier
  au premier démarrage.

Ce que la relecture n'a pas trouvé à redire : aucun contenu de message n'est interprété
par la page (ni HTML ni lien actif), les demandes de désinscription ne peuvent pas viser
le réseau local, aucune vérification de certificat n'est désactivée, et les demandes
venues d'un autre site sont refusées.

Ce qui reste vrai, et qu'il faut savoir :

- **Les secrets des boîtes sont en clair dans le dossier de données** (mots de passe
  IMAP, jeton Microsoft, compte Signal Spam), dans des fichiers lisibles par le seul
  compte du serveur : un conteneur n'a pas de coffre du système. Sous Unraid, ce compte
  (`nobody`) est aussi celui des autres conteneurs et des partages réseau : ne pas
  exporter le partage `appdata`, et traiter ses sauvegardes comme des données privées.
- **Le mot de passe de l'administrateur est en clair dans les réglages du conteneur**
  (variable d'environnement), comme pour tout conteneur.
- **Quelqu'un du réseau peut empêcher de nouvelles connexions** en multipliant les
  essais refusés (la limite d'ensemble vaut pour tous). Les sessions déjà ouvertes
  continuent de fonctionner.
- **Une personne connectée peut faire essayer par le serveur une connexion vers une
  machine du réseau**, en ajoutant une boîte IMAP à l'adresse de son choix.
- La relecture est celle de l'auteur du code, pas un audit indépendant, et n'a pas
  porté sur l'image publiée elle-même.

Pour être prévenu des failles à venir dans les dépendances : activer les alertes
Dependabot du dépôt (Settings, Advanced Security). Elles ne couvrent ni la version de
Go ni l'image de base.

### Limites

- Prévu pour le réseau local. Depuis l'extérieur, passer par un VPN : le serveur n'est
  pas fait pour être exposé directement sur Internet, et il ne connaît pas encore les
  proxys inverses (il verrait tous les postes sous une seule adresse).
- Téléphone (étape 3) : vérifié ici sur un téléphone simulé (Chrome, écran de 393 x 780
  et de 360 x 640, tactile, téléphone couché), sur de fausses boîtes Outlook et Gmail,
  puis confirmé sur un vrai téléphone Android avec Chrome. Non vérifié : Firefox pour
  Android, Safari sur iPhone. Avec le certificat auto-signé, le navigateur ne
  propose sans doute pas d'installer la page comme une application : le raccourci
  d'écran d'accueil s'ouvre alors dans le navigateur, avec sa barre d'adresse.
- L'identifiant d'application du fork (voir « Identifiant d'application ») est
  enregistré, et la connexion avec lui est confirmée sur une vraie boîte Hotmail ; elle
  n'a pas pu être essayée ici, Microsoft n'étant pas joignable depuis l'environnement de
  test. Éditeur non vérifié auprès de Microsoft : un compte professionnel ou scolaire
  peut demander l'accord d'un administrateur de son organisation.
- Publication (étape 4) : le flux GitHub a construit, essayé et publié l'image 1.0.0,
  qui tourne sur un vrai serveur Unraid. Le modèle Unraid n'est vérifié ici que par des
  outils (analyse du XML) : il n'a pas encore servi dans Unraid ni passé l'analyse du
  site des Community Applications. L'image n'a jamais été construite ici (pas de
  Docker) : chaque changement du `Dockerfile.web` est essayé pour la première fois par
  le flux GitHub, qui s'arrête avant de publier si la construction ou l'essai échouent.
  La création de la page « Releases » n'est vérifiée ici qu'avec un faux `gh` (première
  publication, version republiée, version sans entrée, refus de GitHub) et par la
  lecture du journal sous plusieurs `awk` ; si elle échoue sur GitHub, l'image est déjà
  publiée et seule la page manque.
- Une seule personne (étape 1) : construite et utilisée sur un vrai serveur Unraid, avec
  de vraies boîtes Hotmail et Free (connexion, corbeille, désinscription, signalement à
  Signal Spam, copier-coller depuis Firefox).
- Plusieurs personnes (étape 2) : image construite et essayée sur un vrai serveur
  Unraid. Vérifié ici : les tests du dépôt, le vrai binaire avec plusieurs personnes
  dans un navigateur (création, première connexion, mot de passe, désactivation,
  suppression, panne et relance d'un moteur, reprise des données de l'étape 1), et tous
  les parcours de l'application rejoués avec le moteur dans son processus à part, sur
  de fausses boîtes.

## Rester à jour avec le dépôt d'origine

Les ajouts sont dans des fichiers à part (`internal/microsoft/`, `internal/imap/oauth.go`,
`internal/imap/dossiers.go`, `internal/cache/dossiers.go`, `internal/synchro/dossiers.go`,
`internal/synchro/corbeille_dossiers.go`, `internal/app/microsoft.go`,
`internal/app/corbeille_microsoft.go`, `internal/imap/apercu.go`,
`internal/synchro/apercu_dossiers.go`, `internal/app/apercu_microsoft.go`,
`internal/cache/recherche.go`, `internal/imap/recherche.go`,
`internal/synchro/recherche_dossiers.go`, `internal/app/recherche.go`,
`internal/desinscription/`, `internal/imap/liste.go`, `internal/imap/page.go`,
`internal/cache/actions.go`, `internal/cache/regles.go`,
`internal/synchro/desinscription_dossiers.go`, `internal/app/actions_microsoft.go`,
`internal/app/synchro_auto.go`, `internal/app/blocage_microsoft.go`,
`internal/app/lettres_microsoft.go`, `internal/app/indesirables_microsoft.go`,
`internal/historique/`, `internal/app/historique.go`, `internal/comptes/reglages.go`,
`internal/generique/`, `internal/imap/motdepasse.go`, `internal/app/imap_generique.go`,
`internal/signalspam/`, `internal/imap/brut.go`, `internal/synchro/brut_dossiers.go`,
`internal/app/signalement.go`, `internal/synchro/gmail_lectures_test.go`,
`internal/app/gmail_lectures_test.go`, `internal/cache/libelles.go`,
`frontend/src/composants/ListeLibelles.vue`, `frontend/src/composants/SignalementMessages.vue`,
`frontend/src/composants/ConnexionImap.vue`, `frontend/src/fournisseurs.js`,
`frontend/src/composants/CorbeilleOutlook.vue`, `frontend/src/composants/ListeDossiers.vue`,
`frontend/src/composants/ApercuMessage.vue`, `frontend/src/composants/RechercheMessages.vue`,
`frontend/src/composants/MenuContextuel.vue`, `frontend/src/composants/ActionsMessages.vue`,
`frontend/src/composants/EcranLettres.vue`, `frontend/src/composants/VidageIndesirables.vue`,
`frontend/src/composants/Administration.vue`, `frontend/src/composants/SectionRepliable.vue`,
`frontend/src/blocages.js`, `frontend/src/reglages.js`, `frontend/src/apparence.js`,
`Dockerfile`, `docker/`, et pour la version web `internal/web/`, `cmd/purgatorius-web/`,
`internal/app/sansfenetre.go`, `frontend/embed.go`, `frontend/src/web.js`,
`frontend/src/composants/Utilisateurs.vue`, `Dockerfile.web`, et pour l'écran étroit
`frontend/src/ecran.js`, `frontend/src/retour.js`, `frontend/src/etroit.css`,
`frontend/src/composants/ListeBlocs.vue`, `frontend/public/`, et pour la publication
`templates/`, `ca_profile.xml`, `.github/workflows/image-web.yml`, `UNRAID.md`,
`PRIVACY.md`, `frontend/src/depot.js`) ; les fichiers d'origine ne reçoivent
que de courtes retouches. Un `git rebase` sur `louis49/purgatorius` reste donc simple.

Une exception : `README.md` est récrit en entier pour présenter Purgatorius Web (le
README d'origine se lit dans le dépôt de louis49). Une mise à jour depuis le projet
d'origine y signalera donc un conflit à chaque fois que son README change : c'est celui
du fork qu'il faut garder. Ses captures (`images/web-*.webp`) sont faites sur une
fausse boîte, avec des expéditeurs inventés ; ne jamais y mettre une vraie boîte.

L'écran étroit est ce qui touche le plus les fichiers d'origine, toujours de la même
façon : un bloc de règles sous `:root[data-etroit]` à la fin de la feuille de style du
composant, et dans `Carte.vue`, `ListeMessages.vue`, `PanneauDetail.vue` et
`BilanPurgatoire.vue` quelques branches de gabarit gardées par `etroit` (tiroir, bande
sous la carte, barre du bas, bouton de retour). Sur un écran large, ces branches ne
s'affichent pas.

Deux retouches de mise en page tiennent à la colonne de gauche, que la liste des dossiers
et le bouton Newsletters rendent plus haute que la fenêtre :

- « Ajouter un axe » (`PileAxes.vue`) déplie ses choix dans la colonne, au lieu d'une
  liste déroulante du système. Celle-ci s'ouvre vers le bas sans tenir compte de la place
  qui reste : en bas de la colonne, ses derniers choix sortaient de l'écran.
- la colonne (`.flanc` de `Carte.vue`) est en `position: relative`. Sans cela, un élément
  placé en absolu sous le bas de la fenêtre agrandissait la page, qui défilait tout
  entière avec la colonne.

Les tables propres aux boîtes à dossiers sont créées à l'ouverture du cache, hors des
migrations d'origine : l'empreinte du schéma ne change pas, un cache Gmail existant n'est
pas recréé.
