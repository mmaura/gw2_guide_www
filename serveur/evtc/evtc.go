// Package evtc contrôle qu'un fichier est un log arcdps complet. Il ne dépend
// pas du serveur, et garde les mêmes règles que gw2_arcdps_loader/src/archive.rs.
package evtc

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrInvalide accompagne tout refus dû au contenu du fichier.
var ErrInvalide = errors.New("log invalide")

func refus(format string, a ...any) error {
	return fmt.Errorf("%w : %s", ErrInvalide, fmt.Sprintf(format, a...))
}

// Verifier renvoie l'extension du log (".zevtc" ou ".evtc"), déduite de son
// contenu. Une archive est décompressée pour de vrai, sans rien garder, et
// s'arrête à tailleMax : la taille annoncée par une archive peut mentir.
func Verifier(chemin string, tailleMax int64) (string, error) {
	f, err := os.Open(chemin)
	if err != nil {
		return "", err
	}
	defer f.Close()
	infos, err := f.Stat()
	if err != nil {
		return "", err
	}
	debut := make([]byte, 4)
	if _, err := io.ReadFull(f, debut); err != nil {
		return "", refus("fichier vide ou trop court")
	}
	if bytes.Equal(debut, []byte("EVTC")) {
		if infos.Size() > tailleMax {
			return "", refus("contenu trop gros")
		}
		return ".evtc", nil
	}
	if !bytes.Equal(debut, []byte("PK\x03\x04")) {
		return "", refus("ni .zevtc ni .evtc")
	}
	archive, err := zip.NewReader(f, infos.Size())
	if err != nil {
		return "", refus("archive illisible ou incomplète")
	}
	if len(archive.File) != 1 {
		return "", refus("l'archive doit contenir un seul fichier")
	}
	contenu, err := archive.File[0].Open()
	if err != nil {
		return "", refus("archive illisible")
	}
	defer contenu.Close()
	if _, err := io.ReadFull(contenu, debut); err != nil || !bytes.Equal(debut, []byte("EVTC")) {
		return "", refus("l'archive ne contient pas de log arcdps")
	}
	lus, err := io.Copy(io.Discard, io.LimitReader(contenu, tailleMax-4+1))
	if err != nil {
		return "", refus("archive abîmée")
	}
	if lus+4 > tailleMax {
		return "", refus("contenu décompressé trop gros")
	}
	return ".zevtc", nil
}
