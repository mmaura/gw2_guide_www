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
var ErrInvalide = errors.New("invalid log")

func refus(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalide, fmt.Sprintf(format, a...))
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
		return "", refus("empty or too short file")
	}
	if bytes.Equal(debut, []byte("EVTC")) {
		if infos.Size() > tailleMax {
			return "", refus("content too large")
		}
		return ".evtc", nil
	}
	if !bytes.Equal(debut, []byte("PK\x03\x04")) {
		return "", refus("neither .zevtc nor .evtc")
	}
	archive, err := zip.NewReader(f, infos.Size())
	if err != nil {
		return "", refus("unreadable or incomplete archive")
	}
	if len(archive.File) != 1 {
		return "", refus("the archive must contain a single file")
	}
	contenu, err := archive.File[0].Open()
	if err != nil {
		return "", refus("unreadable archive")
	}
	defer contenu.Close()
	if _, err := io.ReadFull(contenu, debut); err != nil || !bytes.Equal(debut, []byte("EVTC")) {
		return "", refus("the archive contains no arcdps log")
	}
	lus, err := io.Copy(io.Discard, io.LimitReader(contenu, tailleMax-4+1))
	if err != nil {
		return "", refus("damaged archive")
	}
	if lus+4 > tailleMax {
		return "", refus("decompressed content too large")
	}
	return ".zevtc", nil
}
