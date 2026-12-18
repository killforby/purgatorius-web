# Journal des versions

Ce qui change d'une version publiée de Purgatorius Web à la suivante, la plus récente en
premier. Les numéros sont ceux de l'image Docker `ghcr.io/killforby/purgatorius-web`.

Le flux de publication reprend l'entrée d'une version pour en faire sa page « Releases »,
et refuse de publier une version qui n'a pas la sienne ici. Un titre de version garde
donc la forme `## 1.2.3 (date)`.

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
