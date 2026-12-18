# Privacy and terms of use

Purgatorius Web is free software that you install and run on your own server. It is an
unofficial fork of [Purgatorius](https://github.com/louis49/purgatorius) by louis49.

*Version française plus bas.*

## Privacy

**The authors of this project receive nothing.** There is no account to create with us,
no telemetry, no analytics, and no server of ours between you and your mailboxes. The
application talks to your mail providers directly from your server.

What stays on your server, in the data folder of the application (`/config` in the
Docker image):

- the message headers of your mailboxes (sender, subject, date, size, folder), kept as a
  cache to draw the map; message text is read only when you ask for a preview or a
  search in the text, and is not kept;
- what lets the application sign in for you: app passwords and mailbox passwords, and
  for Outlook, Hotmail and Live a sign-in token issued by Microsoft (your Microsoft
  password is typed on the Microsoft page and never goes through the application);
- your settings, the history of your actions (what was done, when, on how many
  messages, and for some actions the address of the sender; never the messages
  themselves), and the accounts of the people you created on your server.

Whoever administers the server can read this folder. Protect it and back it up like any
private data.

What leaves your server, and only when you ask:

- connections to your mail providers (Google, Microsoft, or the IMAP server of your
  mailbox) to read and sort your mail;
- a report to [Signal Spam](https://www.signal-spam.fr): the full message you report and
  your Signal Spam credentials are sent to signal-spam.fr;
- an unsubscribe request, sent to the address or link the newsletter itself gives.

**Microsoft accounts.** The application is registered with Microsoft under the name
"Purgatorius Web". It asks for two permissions: access to your mailbox over IMAP (read,
move and delete messages; it cannot send mail) and keeping that access so that it does
not ask you to sign in at each synchronization. The token stays on your server. You can
remove the access at any time from your Microsoft account, in the list of applications
you have given access to; deleting the mailbox in Purgatorius Web also erases the token
from your server.

## Terms of use

Purgatorius Web is distributed under the
[GNU Affero General Public License, version 3 or later](LICENSE). It is provided as is, without
warranty of any kind: you use it at your own risk, on mailboxes you are entitled to
access. Actions such as moving messages to Trash or emptying a folder are confirmed
before they run, but they act on your real mailbox.

This project is not affiliated with Microsoft, Google, Signal Spam, or the original
Purgatorius project.

Questions: [GitHub issues](https://github.com/killforby/purgatorius-web/issues).

---

# Confidentialité et conditions d'utilisation

Purgatorius Web est un logiciel libre que vous installez et faites tourner sur votre
propre serveur. C'est un fork non officiel de
[Purgatorius](https://github.com/louis49/purgatorius), de louis49.

## Confidentialité

**Les auteurs de ce projet ne reçoivent rien.** Aucun compte à créer chez nous, aucune
télémétrie, aucune statistique, aucun serveur à nous entre vous et vos boîtes mail.
L'application parle à vos messageries directement depuis votre serveur.

Ce qui reste sur votre serveur, dans le dossier de données de l'application (`/config`
dans l'image Docker) :

- les en-têtes des messages de vos boîtes (expéditeur, objet, date, taille, dossier),
  gardés en cache pour dessiner la carte ; le texte d'un message n'est lu que lorsque
  vous demandez un aperçu ou une recherche dans le texte, et n'est pas gardé ;
- ce qui permet à l'application de se connecter pour vous : mots de passe d'application
  et mots de passe de boîte, et pour Outlook, Hotmail et Live un jeton de connexion
  délivré par Microsoft (votre mot de passe Microsoft se saisit sur la page de Microsoft
  et ne passe jamais par l'application) ;
- vos réglages, l'historique de vos actions (ce qui a été fait, quand, sur combien de
  messages, et pour certaines actions l'adresse de l'expéditeur ; jamais les messages
  eux-mêmes), et les comptes des personnes que vous avez créées sur votre serveur.

La personne qui administre le serveur peut lire ce dossier. Protégez-le et
sauvegardez-le comme toute donnée privée.

Ce qui sort de votre serveur, et seulement quand vous le demandez :

- les connexions à vos messageries (Google, Microsoft, ou le serveur IMAP de votre
  boîte) pour lire et trier votre courrier ;
- un signalement à [Signal Spam](https://www.signal-spam.fr) : le message signalé, en
  entier, et vos identifiants Signal Spam partent vers signal-spam.fr ;
- une demande de désinscription, envoyée à l'adresse ou au lien que la newsletter donne
  elle-même.

**Comptes Microsoft.** L'application est enregistrée chez Microsoft sous le nom
« Purgatorius Web ». Elle demande deux autorisations : l'accès à votre boîte par IMAP
(lire, déplacer et supprimer des messages ; elle ne peut pas en envoyer) et la
conservation de cet accès, pour ne pas vous redemander de vous connecter à chaque
synchronisation. Le jeton reste sur votre serveur. Vous pouvez retirer l'accès à tout
moment depuis votre compte Microsoft, dans la liste des applications autorisées ;
supprimer la boîte dans Purgatorius Web efface aussi le jeton de votre serveur.

## Conditions d'utilisation

Purgatorius Web est distribué sous la
[licence publique générale GNU Affero, version 3 ou ultérieure](LICENSE). Il est fourni tel quel, sans
aucune garantie : vous l'utilisez à vos risques, sur des boîtes auxquelles vous avez le
droit d'accéder. Les actions comme la mise à la corbeille ou le vidage d'un dossier sont
confirmées avant d'être lancées, mais elles agissent sur votre vraie boîte.

Ce projet n'est affilié ni à Microsoft, ni à Google, ni à Signal Spam, ni au projet
Purgatorius d'origine.

Questions : [GitHub issues](https://github.com/killforby/purgatorius-web/issues).
