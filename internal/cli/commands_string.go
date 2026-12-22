package cli

import (
	"bufio"
	"crypto/aes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

func cmdCryptString(_ *App, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("crypt-string", flag.ContinueOnError)
	horasphereDir := fs.String("horasphere-dir", "../horasphere-intelcom-web", "path to the Horasphere source checkout")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: crypt-string [flags] [encrypt|decrypt]")
		fs.PrintDefaults()
	}
	if done, err := parseFlags(fs, args, out); done {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("specify at most one action: encrypt or decrypt")
	}
	reader := bufio.NewReader(os.Stdin)
	action := fs.Arg(0)
	if action == "" {
		fmt.Fprint(os.Stderr, "Choisir : 1 = encrypter, 2 = décrypter : ")
		choice, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read action: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "1", "encrypt", "encrypter", "chiffrer":
			action = "encrypt"
		case "2", "decrypt", "decrypter", "décrypter", "dechiffrer", "déchiffrer":
			action = "decrypt"
		default:
			return fmt.Errorf("invalid action: select 1 to encrypt or 2 to decrypt")
		}
	} else if action != "encrypt" && action != "decrypt" {
		return fmt.Errorf("specify exactly one action: encrypt or decrypt")
	}
	var value string
	var err error
	interactive := term.IsTerminal(int(os.Stdin.Fd()))
	if interactive {
		fmt.Fprint(os.Stderr, "Valeur : ")
		input, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return fmt.Errorf("read value: %w", err)
		}
		value = string(input)
	} else {
		value, err = readStringInput(reader)
		if err != nil {
			return err
		}
	}
	key, err := endpointKey(*horasphereDir)
	if err != nil {
		return err
	}
	return cryptString(action, key, value, out, interactive)
}

func readStringInput(in io.Reader) (string, error) {
	const maxInput = 1 << 20
	input, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil {
		return "", fmt.Errorf("read value: %w", err)
	}
	if len(input) == 0 {
		return "", fmt.Errorf("no input value provided")
	}
	if len(input) > maxInput {
		return "", fmt.Errorf("input value exceeds %d bytes", maxInput)
	}
	value := string(input)
	if strings.HasSuffix(value, "\n") {
		value = strings.TrimSuffix(value, "\n")
		value = strings.TrimSuffix(value, "\r")
	}
	return value, nil
}

func cryptString(action, key, value string, out io.Writer, showBoth bool) error {
	var result string
	if action == "encrypt" {
		if !utf8.ValidString(value) {
			return fmt.Errorf("input value is not valid UTF-8")
		}
		block, err := aes.NewCipher([]byte(key))
		if err != nil {
			return fmt.Errorf("invalid AES key: %w", err)
		}
		result = encryptWithBlock(block, value)
	} else {
		var err error
		result, err = decryptHorasphereValue(key, value)
		if err != nil {
			return err
		}
	}
	var err error
	if showBoth {
		_, err = fmt.Fprintf(out, "Avant : %s\nAprès : %s\n", value, result)
	} else {
		_, err = fmt.Fprintln(out, result)
	}
	return err
}
