<p align="center">
  <img src="build/appicon.png" alt="Icône de Purgatorius Web" width="112">
</p>

# Purgatorius Web

[![Image web](https://github.com/killforby/purgatorius-web/actions/workflows/image-web.yml/badge.svg)](https://github.com/killforby/purgatorius-web/actions/workflows/image-web.yml)
[![Licence : AGPL v3](https://img.shields.io/badge/Licence-AGPL_v3-blue.svg)](LICENSE)

La carte de vos boîtes mail pour faire le ménage, dans le navigateur, sur votre propre
serveur.

Purgatorius Web dessine chaque boîte en treemap interactif (par domaine, expéditeur,
dossier, période...) : on voit d'un coup d'œil ce qui prend la place, on zoome dans les
blocs, puis on nettoie. Il fonctionne avec Gmail, Outlook, Hotmail, Live et les autres
messageries IMAP. Il s'installe en un seul conteneur Docker (Unraid, NAS, serveur maison)
et s'utilise depuis un ordinateur ou un téléphone, derrière une page de connexion.

> Fork non officiel de [Purgatorius](https://github.com/louis49/purgatorius),
> l'application de bureau pour Gmail écrite par louis49 : la carte, le Purgatoire et
> l'idée viennent de son projet. Ce dépôt y ajoute d'autres messageries et une version
> web.

> **English.** Purgatorius Web draws your mailboxes as an interactive treemap, so you
> see what takes the space and clean it up: Gmail, Outlook / Hotmail / Live and other
> IMAP mailboxes, in the browser, self-hosted in one Docker container, with a login
> page, several users and a phone layout. Interface in English and French. Unraid
> guide: [UNRAID.md](UNRAID.md). Privacy and terms: [PRIVACY.md](PRIVACY.md).
> Unofficial fork of Purgatorius by louis49.

## Aperçu

<p align="center">
  <img src="images/web-carte.webp" alt="La carte d'une boîte Outlook dans le navigateur : les domaines en blocs proportionnels à leur taille, les dossiers à gauche, le détail du bloc choisi à droite" width="900">
</p>

<p align="center">
  <img src="images/web-liste.webp" alt="La même boîte en liste : une ligne par domaine, du plus gros au plus petit, deux lignes choisies et leur cumul à droite" width="900">
</p>

<p align="center">
  <img src="images/web-telephone.webp" alt="Sur téléphone : la carte, la même vue en liste, la liste des messages avec ses actions en bas, et le tiroir des comptes et des dossiers" width="900">
</p>

Captures faites sur une boîte de démonstration : toutes les données sont fictives.

## Vos boîtes mail

| Messagerie | Connexion |
|---|---|
| **Gmail** | Mot de passe d'application (IMAP), comme dans le projet d'origine |
| **Outlook, Hotmail, Live** | OAuth2 : on se connecte sur la page de Microsoft avec un code affiché par l'application. Le mot de passe du compte ne passe jamais par Purgatorius Web, et l'accès se retire à tout moment depuis le compte Microsoft |
| **Autres messageries** | Orange, Free, Infomaniak ou tout autre serveur IMAP : adresse, serveur et mot de passe de la boîte |

Plusieurs boîtes peuvent être ajoutées, chacune avec son nom et sa couleur. Quand un
accès Microsoft expire, un bouton rouvre la connexion déjà remplie : la carte et le
Purgatoire sont conservés.

<p align="center">
  <img src="images/web-comptes.webp" alt="L'écran d'ajout d'un compte : Gmail, Outlook Hotmail Live, ou une autre messagerie IMAP" width="760">
</p>

## Faire le ménage

- **La carte** : surface par taille (libérer de la place) ou par nombre de messages
  (désencombrer), plusieurs axes à combiner, zoom bloc par bloc. Les mêmes blocs se
  lisent aussi en liste, du plus gros au plus petit.
- **Le Purgatoire** : on y réunit ce qu'on veut supprimer, on relit, puis on envoie à la
  corbeille de la boîte. Rien ne part sans confirmation.
- **Corbeille et courrier indésirable** : les voir dans la carte, y déplacer des
  messages, les vider (suppression définitive, confirmée avec le détail de ce qui part).
- **Newsletters** : la liste des plus gros expéditeurs et ce que chacun propose pour se
  désabonner, avec la désinscription en un clic quand l'expéditeur la prévoit.
- **Expéditeurs bloqués** : leurs prochains messages vont au courrier indésirable après
  chaque synchro.
- **Signalement** d'un message à [Signal Spam](https://www.signal-spam.fr), avec votre
  propre compte.
- **Recherche** par mots dans l'objet et l'expéditeur, et sur demande dans le texte des
  mails.
- **Aperçu d'un message** : son texte et la liste de ses pièces jointes, sans rien
  télécharger.

Ce qui est disponible dépend de la messagerie :

| | Gmail | Outlook, Hotmail, Live | Autres messageries IMAP |
|---|---|---|---|
| Carte, recherche rapide, Purgatoire, corbeille | oui | oui | oui ; la corbeille quand le serveur désigne la sienne |
| Aperçu d'un message, recherche dans le texte | oui | oui | oui |
| Liste des dossiers (des libellés pour Gmail) | oui | oui | oui |
| Spam et corbeille dans la carte | oui, à part | oui | oui |
| Désinscription, Newsletters | oui | oui | quand le serveur désigne sa corbeille (Free par exemple) |
| Indésirables, vidages, expéditeurs bloqués | oui | oui | quand le serveur désigne sa corbeille |
| Signalement à Signal Spam | oui | oui | oui |

Pour Gmail, tout ce qui dépasse la première ligne date de la version 1.0.2.

Purgatorius Web ne télécharge que les en-têtes des messages (expéditeur, objet, date,
taille, dossier). Le texte d'un mail n'est lu que pour un aperçu ou une recherche dans
le texte, et n'est pas gardé. La lecture ne marque aucun message comme lu.

## Connexion et utilisateurs

- **Page de connexion** en HTTPS : un identifiant et un mot de passe, des tentatives
  limitées, une session qui dure 30 jours après la dernière visite.
- **Plusieurs personnes** sur le même serveur : l'administrateur en crée jusqu'à dix,
  avec un mot de passe provisoire que chacune remplace à sa première connexion.
- **Un espace par personne** : ses boîtes, son historique, ses réglages et son compte
  Signal Spam. Personne ne voit les boîtes des autres depuis l'interface.
- **Sur téléphone** : la même adresse dans le navigateur. L'écran passe en une colonne,
  avec un tiroir, la carte ou la même vue en liste, et les actions en bas.

<p align="center">
  <img src="images/web-utilisateurs.webp" alt="L'onglet Utilisateurs de l'écran Administration : l'administrateur, une personne créée avec un mot de passe provisoire, et le formulaire d'ajout" width="760">
</p>

## Au quotidien

- **Synchronisation automatique** : chaque boîte est relue toutes les heures (30
  minutes, 1, 3 ou 12 heures au choix), que la page soit ouverte ou non.
- **Historique** : chaque action laisse une ligne (corbeille, indésirables, vidages,
  désinscriptions, blocages, signalements) avec la date, le nombre de messages et ce que
  cela a donné. Il ne garde ni l'objet ni le contenu des messages.
- **Réglages** : thème clair ou sombre, mode daltonien, français ou anglais.

<p align="center">
  <img src="images/web-historique.webp" alt="L'onglet Historique de l'écran Administration : la place libérée, puis une ligne par action" width="760">
</p>

## Installation

### Unraid

Depuis l'onglet Apps, cherchez « Purgatorius Web ». Tant que l'application n'y est pas
listée, le modèle s'ajoute à la main : la marche à suivre est dans
[UNRAID.md](UNRAID.md) (en anglais).

### Docker

```bash
docker run -d --name purgatorius-web \
  -p 8443:8443 \
  -v /chemin/vers/config:/config \
  -e PURGATORIUS_USER=admin \
  -e PURGATORIUS_PASSWORD='un mot de passe de 8 caracteres au moins' \
  --restart unless-stopped \
  ghcr.io/killforby/purgatorius-web:latest
```

Ouvrez ensuite `https://VOTRE-SERVEUR:8443`. Le certificat est autosigné : le navigateur
affiche un avertissement la première fois.

| Réglage | Rôle |
|---|---|
| `/config` | Tout ce que l'application garde. Le dossier doit appartenir au compte du conteneur, `99:100` |
| `PURGATORIUS_USER` | Identifiant de l'administrateur |
| `PURGATORIUS_PASSWORD` | Son mot de passe, 8 caractères au moins. Le conteneur refuse de démarrer sans lui |
| `PURGATORIUS_MS_CLIENT_ID` | Facultatif : votre propre identifiant d'application Microsoft, à la place de celui du projet |

### Depuis les sources

```bash
docker build -f Dockerfile.web -t purgatorius-web .
```

## Sécurité et confidentialité

- **Réseau local ou VPN seulement.** L'interface peut déplacer et supprimer du courrier :
  ne l'exposez pas directement sur Internet.
- **Le dossier `/config` est privé.** Il contient les mots de passe des boîtes et les
  jetons de connexion, en clair, ainsi que le cache. Ne le partagez pas, ne l'exportez
  pas en partage réseau, et sauvegardez-le comme une donnée personnelle.
- **Restez à jour.** Chaque version publiée est reconstruite avec les dernières
  corrections de sécurité de Go ; une image installée ne se met pas à jour seule. Ce
  qu'une relecture de sécurité a trouvé et corrigé, et ce qui reste à savoir, est
  décrit dans [FORK.md](FORK.md), « Relecture de sécurité ».
- **Rien ne part ailleurs.** Aucune télémétrie, aucun serveur du projet entre vous et
  vos messageries. Le détail est dans [PRIVACY.md](PRIVACY.md).
- **Comptes Microsoft.** L'application est enregistrée chez Microsoft sous le nom
  « Purgatorius Web », avec un éditeur non vérifié : un compte personnel accepte l'accès
  lui-même, un compte professionnel ou scolaire peut demander l'accord de son
  administrateur.

## Où en est le projet

Utilisé sur de vraies boîtes Hotmail et Free, sur un serveur Unraid, depuis un
ordinateur et un téléphone Android. À savoir :

- Gmail a depuis la version 1.0.2 ce que le fork avait ajouté pour Outlook : aperçu,
  recherche dans le texte, désinscription, écran Newsletters, signalement, liste des
  libellés, mise en spam, expéditeurs bloqués. Son spam et sa corbeille ont leur carte à
  part de « Tous les messages », et peuvent être vidés.
- Orange n'a pas encore été vérifié sur une vraie boîte, et les actions qui modifient
  la boîte n'y sont pas ouvertes.
- Non essayé : Firefox pour Android, Safari sur iPhone.

Chaque fonction, ses limites et ce qui a été vérifié sur de vraies boîtes sont décrits
dans [FORK.md](FORK.md).

## Documentation

- [UNRAID.md](UNRAID.md) : installation et utilisation sur Unraid (anglais).
- [FORK.md](FORK.md) : le détail de chaque fonction et de la version web.
- [PRIVACY.md](PRIVACY.md) : confidentialité et conditions d'utilisation.
- [CHANGELOG.md](CHANGELOG.md) : ce qui change d'une version à l'autre. Chaque version
  publiée a aussi sa page dans les
  [Releases](https://github.com/killforby/purgatorius-web/releases).
- Une question, un problème : les
  [issues de ce dépôt](https://github.com/killforby/purgatorius-web/issues). Merci de ne
  pas les adresser au projet d'origine.

## Application de bureau

Le code de l'application de bureau d'origine est toujours dans ce dépôt, mais ce fork
ne publie que l'image de la version web. Pour une application de bureau prête à
l'emploi (macOS, Windows, Linux, pour Gmail), voyez le
[projet d'origine](https://github.com/louis49/purgatorius) et ses téléchargements.

## Crédits et licence

Purgatorius est l'œuvre de [louis49](https://github.com/louis49/purgatorius). Si
l'application vous est utile, c'est son travail qu'il faut soutenir : les liens sont
dans le README de son projet.

Licence AGPL-3.0-or-later, comme le projet d'origine. Voir [LICENSE](LICENSE).

Projet indépendant, sans lien avec Google, Microsoft, Signal Spam ni les fournisseurs
de messagerie cités. Leurs noms sont des marques de leurs titulaires, employées ici pour
désigner les services avec lesquels ce logiciel fonctionne.
