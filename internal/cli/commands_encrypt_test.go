package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestEncryptWorkbookPreservesDataAndEncryptsPasswords(t *testing.T) {
	const key = "@@@@@@@@@@@@@@@@"
	inputPath := filepath.Join(t.TempDir(), "credentials.xlsx")
	outputPath := filepath.Join(t.TempDir(), "encrypted.xlsx")
	input := excelize.NewFile()
	for cell, value := range map[string]string{
		"A1": "username", "B1": "cleartextpassword", "C1": "extra",
		"A2": "user-one", "B2": " spaced secret ", "C2": "keep",
		"A4": "user-two", "B4": "mot de passe é", "C4": "also keep",
	} {
		if err := input.SetCellStr("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := input.NewSheet("Other"); err != nil {
		t.Fatal(err)
	}
	if err := input.SetCellStr("Other", "A1", "other sheet"); err != nil {
		t.Fatal(err)
	}
	if err := input.SaveAs(inputPath); err != nil {
		t.Fatal(err)
	}
	input.Close()

	count, err := encryptExcelFile(inputPath, outputPath, key)
	if err != nil || count != 2 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	result, err := excelize.OpenFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	for _, test := range []struct {
		sheet, cell, want string
	}{
		{"Sheet1", "A2", "user-one"},
		{"Sheet1", "B2", " spaced secret "},
		{"Sheet1", "C2", "keep"},
		{"Sheet1", "D1", "encryptedpassword"},
		{"Sheet1", "D2", "n64AkMI2GQlwEcm2vUY9sw=="},
		{"Sheet1", "D3", ""},
		{"Sheet1", "D4", encryptTestValue(t, key, "mot de passe é")},
		{"Other", "A1", "other sheet"},
	} {
		got, err := result.GetCellValue(test.sheet, test.cell)
		if err != nil || got != test.want {
			t.Errorf("%s!%s: got %q, want %q; err=%v", test.sheet, test.cell, got, test.want, err)
		}
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("output permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestEncryptCommandUsesEndpointKey(t *testing.T) {
	t.Setenv("TOMCAT_ENCRYPTION", "CCCCCCCCCCCCCCCC")
	t.Setenv("HORASPHERE_CONFIG_KEY", "AAAAAAAAAAAAAAAA")
	inputPath := filepath.Join(t.TempDir(), "credentials.xlsx")
	outputPath := filepath.Join(t.TempDir(), "encrypted.xlsx")
	createEncryptedWorkbook(t, inputPath, [][]string{{"username", "cleartextpassword"}, {"user", " spaced secret "}})
	var out bytes.Buffer
	if err := (&App{}).Execute([]string{"encrypt", "--input", inputPath, "--output", outputPath, "--horasphere-dir", createTestHorasphereCheckout(t)}, &out); err != nil {
		t.Fatal(err)
	}
	result, err := excelize.OpenFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	got, err := result.GetCellValue("Sheet1", "C2")
	if err != nil || got != "n64AkMI2GQlwEcm2vUY9sw==" {
		t.Fatalf("unexpected encrypted result: %q, err=%v", got, err)
	}
}

func TestEncryptAndDecryptDefaultInputFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TOMCAT_ENCRYPTION", "CCCCCCCCCCCCCCCC")
	t.Setenv("HORASPHERE_CONFIG_KEY", "AAAAAAAAAAAAAAAA")
	downloads := filepath.Join(home, "Downloads")
	if err := os.Mkdir(downloads, 0o700); err != nil {
		t.Fatal(err)
	}
	createEncryptedWorkbook(t, filepath.Join(downloads, "cleartoencripted.xlsx"),
		[][]string{{"username", "cleartextpassword"}, {"user", "secret"}})
	createEncryptedWorkbook(t, filepath.Join(downloads, "encriptedtoclear.xlsx"),
		[][]string{{"username", "password"}, {"user", encryptTestValue(t, "@@@@@@@@@@@@@@@@", "secret")}})
	horasphereDir := createTestHorasphereCheckout(t)
	for _, test := range []struct {
		command string
		output  string
	}{
		{"encrypt", "cleartoencripted_encrypte.xlsx"},
		{"decrypt", "encriptedtoclear_decrypted.xlsx"},
	} {
		var out bytes.Buffer
		if err := (&App{}).Execute([]string{test.command, "--horasphere-dir", horasphereDir}, &out); err != nil {
			t.Fatalf("%s: %v", test.command, err)
		}
		if _, err := os.Stat(filepath.Join(downloads, test.output)); err != nil {
			t.Fatalf("%s output: %v", test.command, err)
		}
	}
}

func TestEncryptWorkbookRejectsInvalidInputWithoutCreatingOutput(t *testing.T) {
	for _, test := range []struct {
		name     string
		headers  []string
		password any
		wantErr  string
	}{
		{"missing header", []string{"username", "password"}, "secret", "cleartextpassword"},
		{"existing output column", []string{"username", "cleartextpassword", "encryptedpassword"}, "secret", "already has"},
		{"numeric password", []string{"username", "cleartextpassword"}, 12345, "text cell"},
		{"missing password", []string{"username", "cleartextpassword"}, "", "row 2"},
		{"too long", []string{"username", "cleartextpassword"}, strings.Repeat("x", 24576), "Excel cell limit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputPath := filepath.Join(t.TempDir(), "input.xlsx")
			outputPath := filepath.Join(t.TempDir(), "output.xlsx")
			book := excelize.NewFile()
			for i, header := range test.headers {
				cell, err := excelize.CoordinatesToCellName(i+1, 1)
				if err != nil {
					t.Fatal(err)
				}
				if err := book.SetCellStr("Sheet1", cell, header); err != nil {
					t.Fatal(err)
				}
			}
			if err := book.SetCellStr("Sheet1", "A2", "user"); err != nil {
				t.Fatal(err)
			}
			if err := book.SetCellValue("Sheet1", "B2", test.password); err != nil {
				t.Fatal(err)
			}
			if err := book.SaveAs(inputPath); err != nil {
				t.Fatal(err)
			}
			book.Close()
			_, err := encryptExcelFile(inputPath, outputPath, "@@@@@@@@@@@@@@@@")
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("got %v, want error containing %q", err, test.wantErr)
			}
			if _, err := os.Stat(outputPath); !os.IsNotExist(err) {
				t.Fatalf("unexpected output workbook, stat err=%v", err)
			}
		})
	}
}

func TestEncryptWorkbookDoesNotOverwriteExistingFile(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "input.xlsx")
	outputPath := filepath.Join(t.TempDir(), "output.xlsx")
	createEncryptedWorkbook(t, inputPath, [][]string{{"username", "cleartextpassword"}, {"user", "secret"}})
	if err := os.WriteFile(outputPath, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := encryptExcelFile(inputPath, outputPath, "@@@@@@@@@@@@@@@@"); err == nil {
		t.Fatal("expected an error for an existing output file")
	}
	content, err := os.ReadFile(outputPath)
	if err != nil || !bytes.Equal(content, []byte("existing")) {
		t.Fatalf("existing output changed: %q, %v", content, err)
	}
}

func TestEncryptCSVAsWorkbook(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "credentials.csv")
	outputPath := filepath.Join(t.TempDir(), "credentials_encrypte.xlsx")
	input := "\ufeffusername,cleartextpassword,note\n001,\" spaced secret \",\"=1+1\"\n002,\"comma,quoted\",note\n"
	if err := os.WriteFile(inputPath, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	count, err := encryptExcelFile(inputPath, outputPath, "@@@@@@@@@@@@@@@@")
	if err != nil || count != 2 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	book, err := excelize.OpenFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for cell, want := range map[string]string{
		"A2": "001", "B2": " spaced secret ", "C2": "=1+1",
		"D1": "encryptedpassword", "D2": "n64AkMI2GQlwEcm2vUY9sw==",
		"A3": "002", "B3": "comma,quoted",
		"D3": encryptTestValue(t, "@@@@@@@@@@@@@@@@", "comma,quoted"),
	} {
		got, err := book.GetCellValue("Sheet1", cell)
		if err != nil || got != want {
			t.Errorf("%s: got %q, want %q; err=%v", cell, got, want, err)
		}
	}
	if formula, err := book.GetCellFormula("Sheet1", "C2"); err != nil || formula != "" {
		t.Fatalf("CSV text must not become an Excel formula: %q, %v", formula, err)
	}
}
