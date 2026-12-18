package web

// Certificat TLS du serveur. Sans certificat fourni, le serveur s'en fabrique
// un (auto-signe) au premier demarrage et le garde : le navigateur demande
// une fois de l'accepter, puis le reconnait. Il est refait avant d'expirer.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	fichierCertificat = "certificat.pem"
	fichierCle        = "cle.pem"
	// dureeCertificat : validite d'un certificat fabrique ici (les systemes
	// d'Apple refusent au-dela de 825 jours).
	dureeCertificat = 800 * 24 * time.Hour
	// margeCertificat : il est refait quand il lui reste moins que cela.
	margeCertificat = 30 * 24 * time.Hour
)

// Certificat rend le certificat du serveur garde dans dossier, en le
// fabriquant s'il manque, s'il ne se lit pas, ou s'il expire bientot. noms :
// noms et adresses IP sous lesquels le serveur est joint (en plus de
// localhost).
func Certificat(dossier string, noms []string, maintenant time.Time) (tls.Certificate, error) {
	cheminCert, cheminCle := filepath.Join(dossier, fichierCertificat), filepath.Join(dossier, fichierCle)
	if c, err := tls.LoadX509KeyPair(cheminCert, cheminCle); err == nil && len(c.Certificate) > 0 {
		if feuille, err := x509.ParseCertificate(c.Certificate[0]); err == nil &&
			maintenant.After(feuille.NotBefore) && maintenant.Add(margeCertificat).Before(feuille.NotAfter) {
			return c, nil
		}
	}
	certPEM, clePEM, err := fabriquerCertificat(noms, maintenant)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	if err := ecrireAtomique(cheminCle, clePEM); err != nil {
		return tls.Certificate{}, err
	}
	if err := ecrireAtomique(cheminCert, certPEM); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPEM, clePEM)
}

func fabriquerCertificat(noms []string, maintenant time.Time) (certPEM, clePEM []byte, err error) {
	cle, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serie, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	modele := &x509.Certificate{
		SerialNumber:          serie,
		Subject:               pkix.Name{CommonName: "Purgatorius"},
		NotBefore:             maintenant.Add(-time.Hour),
		NotAfter:              maintenant.Add(dureeCertificat),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	for _, n := range noms {
		switch ip := net.ParseIP(n); {
		case n == "" || n == "localhost":
		case ip != nil:
			modele.IPAddresses = append(modele.IPAddresses, ip)
		default:
			modele.DNSNames = append(modele.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, modele, modele, &cle.PublicKey, cle)
	if err != nil {
		return nil, nil, err
	}
	cleDER, err := x509.MarshalECPrivateKey(cle)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: cleDER}), nil
}

// ecrireAtomique ecrit le fichier d'un seul coup (fichier voisin, puis
// renommage), lisible par son seul proprietaire.
func ecrireAtomique(chemin string, contenu []byte) error {
	f, err := os.CreateTemp(filepath.Dir(chemin), "."+filepath.Base(chemin)+".*")
	if err != nil {
		return err
	}
	provisoire := f.Name()
	_, errEcriture := f.Write(contenu)
	errMode := f.Chmod(0o600)
	errFermeture := f.Close()
	if err := errors.Join(errEcriture, errMode, errFermeture); err != nil {
		_ = os.Remove(provisoire)
		return err
	}
	if err := os.Rename(provisoire, chemin); err != nil {
		_ = os.Remove(provisoire)
		return err
	}
	return nil
}
