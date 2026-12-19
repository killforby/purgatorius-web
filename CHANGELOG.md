# Journal des versions

Ce qui change d'une version publiée de Purgatorius Web à la suivante, la plus récente en
premier. Les numéros sont ceux de l'image Docker `ghcr.io/killforby/purgatorius-web`.

Le flux de publication reprend l'entrée d'une version pour en faire sa page « Releases »,
et refuse de publier une version qui n'a pas la sienne ici. Un titre de version garde
donc la forme `## 1.2.3 (date)`.

## 1.0.2 (19 décembre 2026)

Gmail rejoint Outlook : ce que Purgatorius Web avait ajouté pour Outlook, Hotmail et Live
fonctionne maintenant aussi pour Gmail. Rien à refaire après la mise à jour : les
données et les sessions ouvertes sont conservées, et un compte Gmail déjà ajouté garde
son mot de passe d'application.

- **Gmail.** Aperçu d'un message (texte et liste des pièces jointes), recherche dans le
  texte des mails, désinscription des lettres d'information, écran Newsletters et
  signalement à Signal Spam, comme pour Outlook. Tout se lit dans « Tous les messages »,
  sans rien écrire dans la boîte ni marquer de message comme lu. Rien à refaire pour un
  compte Gmail déjà ajouté.
- **Libellés de Gmail.** Une liste « Libellés » dans la colonne de gauche, avec le
  nombre de mails de chacun. Un clic ne garde que les mails du libellé, dans la carte,
  la liste et la recherche ; une croix retire le filtre.
- **Spam et corbeille de Gmail.** Deux lignes de plus en bas de la liste « Libellés »,
  avec leur nombre de mails. Gmail ne les range pas avec le reste : un clic ouvre leur
  propre carte, à part de « Tous les messages ». On peut y afficher un mail, chercher
  et signaler à Signal Spam. Rien à refaire pour un compte Gmail déjà ajouté : ils sont
  lus à la synchronisation suivante.
- **Vider le spam et la corbeille de Gmail.** Un bouton sur leur ligne. Une fenêtre
  montre le nombre de mails et les principaux expéditeurs avant de confirmer ; la
  suppression est définitive, et ne porte que sur les mails vus à la dernière
  synchronisation.
- **Mettre en spam et bloquer un expéditeur, pour Gmail.** Par le clic droit ou le
  bouton « Actions », avec confirmation. Gmail garde le spam 30 jours. Les nouveaux
  mails d'un expéditeur bloqué partent au spam après chaque synchronisation, comme pour
  Outlook, et l'écran Newsletters a son onglet « Bloqués ».
- **Publication.** Versions d'essai : un numéro comme `1.0.3-essai.1` est publié sous
  ce seul numéro, sans toucher à `latest` ni créer de page « Releases ». La
  vérification automatique du dépôt ne compile plus l'application de bureau pour
  macOS, que ce fork ne distribue pas.

## 1.0.1 (18 décembre 2026)

Version de sécurité, à installer. Elle corrige ce qu'une relecture de sécurité a trouvé
dans la 1.0.0. Rien à refaire après la mise à jour : les données et les sessions ouvertes
sont conservées.

- **Connexion.** Des essais envoyés en même temps ne passent plus la limite des essais,
  et se connecter à son compte ne rend plus d'essais sur celui d'un autre.
- **Image.** Construite avec le dernier correctif de Go (1.27.5 à ce jour), qui corrige
  17 failles connues de la bibliothèque standard présentes dans la 1.0.0. Chaque version
  publiée reprend désormais le dernier correctif paru.
- **Sessions.** Une copie du fichier des sessions ne permet plus d'essayer rapidement
  des mots de passe d'administrateur.
- **Dépendances.** `golang.org/x/net` et Echo mis à jour (Echo n'entre pas dans l'image).
- **Documentation.** Ce que la relecture a trouvé, corrigé, et ce qui reste à savoir :
  rubrique « Relecture de sécurité » de
  [FORK.md](https://github.com/killforby/purgatorius-web/blob/main/FORK.md).

## 1.0.0 (18 décembre 2026)

Première version publique.

- Boîtes Outlook, Hotmail et Live (connexion par Microsoft, sans mot de passe
  d'application), Gmail, et autres messageries IMAP (Orange, Free, Infomaniak...).
- La carte des messages et sa vue en liste, le Purgatoire, la corbeille, le courrier
  indésirable, la désinscription des lettres d'information, les expéditeurs bloqués et
  le signalement à Signal Spam.
- Version web pour Unraid et Docker : page de connexion en HTTPS, plusieurs personnes
  avec chacune son espace, mise en page pour téléphone.
