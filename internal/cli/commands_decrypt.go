package cli

import (
	"bufio"
	"crypto/aes"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/term"
)

func cmdDecrypt(_ *App, args []string, out io.Writer) error {
	return runDecrypt(args, out, endpointKey)
}

func runDecrypt(args []string, out io.Writer, getKey func(string) (string, error)) error {
	fs := flag.NewFlagSet("decrypt", flag.ContinueOnError)
	input := fs.String("input", "", "Excel workbook with username and password columns (default: ~/Downloads/encriptedtoclear.xlsx)")
	output := fs.String("output", "", "output workbook path (default: ~/Downloads/<name>_decrypted.xlsx)")
	horasphereDir := fs.String("horasphere-dir", "../horasphere-intelcom-web", "path to the Horasphere source checkout")
	if done, err := parseFlags(fs, args, out); done {
		return err
	}
	if *input == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("resolve Downloads folder: %w", err)
		}
		*input = filepath.Join(home, "Downloads", "encriptedtoclear.xlsx")
	}
	if len(fs.Args()) != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *output == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("resolve Downloads folder: %w", err)
		}
		base := strings.TrimSuffix(filepath.Base(*input), filepath.Ext(*input))
		*output = filepath.Join(home, "Downloads", base+"_decrypted.xlsx")
	}

	key, err := getKey(*horasphereDir)
	if err != nil {
		return err
	}
	count, err := decryptExcelFile(*input, *output, key)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Decrypted %d rows: %s\n", count, *output)
	return err
}

func endpointKey(horasphereDir string) (string, error) {
	return endpointKeyWithPrompt(horasphereDir, true, nil)
}

func (a *App) endpointKeyForTUI(horasphereDir string) (string, error) {
	return endpointKeyWithPrompt(horasphereDir, false, a.loadCryptoKeys)
}

func endpointKeyWithPrompt(horasphereDir string, allowPrompt bool, loadStored func() (map[string]string, error)) (string, error) {
	tomcatKey, configKey, err := endpointSecrets(allowPrompt, loadStored)
	if err != nil {
		return "", err
	}
	codeKey, err := endpointCodeKey(horasphereDir)
	if err != nil {
		return "", err
	}
	return deriveEndpointKey(configKey, codeKey, tomcatKey)
}

func endpointSecrets(allowPrompt bool, loadStored func() (map[string]string, error)) (string, string, error) {
	var responses map[string]string
	if os.Getenv("TOMCAT_ENCRYPTION") == "" || os.Getenv("HORASPHERE_CONFIG_KEY") == "" {
		var err error
		responses, err = loadKeyResponses("responses.txt")
		if err != nil {
			return "", "", err
		}
		if responses == nil && loadStored != nil {
			responses, err = loadStored()
			if err != nil {
				return "", "", err
			}
		}
	}
	tomcatKey, err := readSecret("TOMCAT_ENCRYPTION", "Valeur tomcat.encryption", responses, allowPrompt)
	if err != nil {
		return "", "", err
	}
	configKey, err := readSecret("HORASPHERE_CONFIG_KEY", "Valeur configurationKey.configKey (id=1)", responses, allowPrompt)
	if err != nil {
		return "", "", err
	}
	return tomcatKey, configKey, nil
}

func loadKeyResponses(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open credential responses: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect credential responses: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s must be a regular file accessible only to its owner", path)
	}
	responses := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(text) == "" || strings.HasPrefix(strings.TrimSpace(text), "#") {
			continue
		}
		name, value, ok := strings.Cut(text, "=")
		if !ok || (name != "TOMCAT_ENCRYPTION" && name != "HORASPHERE_CONFIG_KEY") || value == "" {
			return nil, fmt.Errorf("invalid credential response at line %d", line)
		}
		if _, exists := responses[name]; exists {
			return nil, fmt.Errorf("duplicate credential response at line %d", line)
		}
		responses[name] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read credential responses: %w", err)
	}
	return responses, nil
}

func readSecret(env, prompt string, responses map[string]string, allowPrompt bool) (string, error) {
	if key := os.Getenv(env); key != "" {
		return key, nil
	}
	if responses != nil {
		if key := responses[env]; key != "" {
			return key, nil
		}
		return "", fmt.Errorf("responses.txt is missing %s", env)
	}
	if !allowPrompt {
		return "", fmt.Errorf("%s is unset; configure keys in the Encryption menu, environment, or responses.txt", env)
	}
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return "", fmt.Errorf("%s is unset and no terminal is available for the key prompt: %w", env, err)
	}
	defer tty.Close()

	fmt.Fprintf(os.Stderr, "%s : ", prompt)
	password, err := term.ReadPassword(int(tty.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", env, err)
	}
	return string(password), nil
}

var endpointKeyPattern = regexp.MustCompile(`\bCODE_END_POINT_KEY\s*=\s*"([^"]+)"`)

func endpointCodeKey(root string) (string, error) {
	source := filepath.Join(root, "intelcom-shared", "src", "main", "java", "com", "horasphere", "intelcom", "shared", "domain", "endpoint", "EndPointCredential.java")
	content, err := os.ReadFile(source)
	if err != nil {
		return "", fmt.Errorf("read Horasphere endpoint key source: %w", err)
	}
	match := endpointKeyPattern.FindSubmatch(content)
	if len(match) != 2 {
		return "", fmt.Errorf("endpoint code key not found in %s", source)
	}
	return string(match[1]), nil
}

func deriveEndpointKey(configKey, codeKey, tomcatKey string) (string, error) {
	keys := []string{configKey, codeKey, tomcatKey}
	for _, key := range keys {
		if len(key) != 16 {
			return "", fmt.Errorf("configuration, endpoint and Tomcat keys must each be 16 ASCII bytes")
		}
		for i := range key {
			if key[i] > 127 {
				return "", fmt.Errorf("configuration, endpoint and Tomcat keys must each be 16 ASCII bytes")
			}
		}
	}
	derived := make([]byte, 16)
	for i := range derived {
		value := (configKey[i] ^ codeKey[i] ^ tomcatKey[i]) % 126
		if value < 32 {
			value += 32
		}
		derived[i] = value
	}
	return string(derived), nil
}

func decryptExcelFile(inputPath, outputPath, key string) (int, error) {
	inputAbs, err := filepath.Abs(inputPath)
	if err != nil {
		return 0, err
	}
	outputAbs, err := filepath.Abs(outputPath)
	if err != nil {
		return 0, err
	}
	if inputAbs == outputAbs {
		return 0, fmt.Errorf("output file must not overwrite the input workbook")
	}

	input, err := excelize.OpenFile(inputPath)
	if err != nil {
		return 0, fmt.Errorf("open input workbook: %w", err)
	}
	defer input.Close()
	sheets := input.GetSheetList()
	if len(sheets) == 0 {
		return 0, fmt.Errorf("input workbook has no worksheets")
	}
	rows, err := input.GetRows(sheets[0])
	if err != nil {
		return 0, fmt.Errorf("read worksheet %q: %w", sheets[0], err)
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("worksheet %q is empty", sheets[0])
	}

	usernameCol, passwordCol := -1, -1
	for i, header := range rows[0] {
		switch strings.ToLower(strings.TrimSpace(header)) {
		case "username":
			usernameCol = i
		case "password":
			passwordCol = i
		}
	}
	if usernameCol < 0 || passwordCol < 0 {
		return 0, fmt.Errorf("worksheet %q must have username and password columns in its first row", sheets[0])
	}

	output := excelize.NewFile()
	defer output.Close()
	const outputSheet = "Sheet1"
	if err := output.SetCellValue(outputSheet, "A1", "username"); err != nil {
		return 0, err
	}
	if err := output.SetCellValue(outputSheet, "B1", "password"); err != nil {
		return 0, err
	}

	outRow, count := 2, 0
	for i, row := range rows[1:] {
		username, password := cellAt(row, usernameCol), strings.TrimSpace(cellAt(row, passwordCol))
		if username == "" && password == "" {
			continue
		}
		if username == "" || password == "" {
			return 0, fmt.Errorf("worksheet row %d must contain both username and password", i+2)
		}
		plaintext, err := decryptHorasphereValue(key, password)
		if err != nil {
			return 0, fmt.Errorf("worksheet row %d: %w", i+2, err)
		}
		if err := output.SetCellValue(outputSheet, fmt.Sprintf("A%d", outRow), username); err != nil {
			return 0, err
		}
		if err := output.SetCellValue(outputSheet, fmt.Sprintf("B%d", outRow), plaintext); err != nil {
			return 0, err
		}
		outRow++
		count++
	}
	if count == 0 {
		return 0, fmt.Errorf("worksheet %q contains no username/password rows", sheets[0])
	}
	if err := saveNewWorkbook(output, outputPath); err != nil {
		return 0, err
	}
	return count, nil
}

func saveNewWorkbook(workbook *excelize.File, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output folder: %w", err)
	}
	outputFile, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create output workbook: %w", err)
	}
	writeErr := workbook.Write(outputFile)
	closeErr := outputFile.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		if removeErr := os.Remove(outputPath); removeErr != nil {
			return fmt.Errorf("save output workbook: %w (also failed to remove incomplete file: %v)", err, removeErr)
		}
		return fmt.Errorf("save output workbook: %w", err)
	}
	return nil
}

func cellAt(row []string, col int) string {
	if col >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[col])
}

func decryptHorasphereValue(key, ciphertext string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", fmt.Errorf("invalid AES key: %w", err)
	}
	encrypted, err := base64.StdEncoding.Strict().DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("invalid Base64 value: %w", err)
	}
	if len(encrypted) == 0 || len(encrypted)%block.BlockSize() != 0 {
		return "", fmt.Errorf("ciphertext length must be a non-zero multiple of %d bytes", block.BlockSize())
	}

	plaintext := make([]byte, len(encrypted))
	for offset := 0; offset < len(encrypted); offset += block.BlockSize() {
		block.Decrypt(plaintext[offset:offset+block.BlockSize()], encrypted[offset:offset+block.BlockSize()])
	}
	padding := int(plaintext[len(plaintext)-1])
	if padding == 0 || padding > block.BlockSize() || padding > len(plaintext) {
		return "", fmt.Errorf("invalid PKCS padding")
	}
	for _, b := range plaintext[len(plaintext)-padding:] {
		if int(b) != padding {
			return "", fmt.Errorf("invalid PKCS padding")
		}
	}
	plaintext = plaintext[:len(plaintext)-padding]
	if !utf8.Valid(plaintext) {
		return "", fmt.Errorf("decrypted value is not valid UTF-8")
	}
	return string(plaintext), nil
}
