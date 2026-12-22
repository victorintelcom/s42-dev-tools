package cli

import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestDecryptCommandWritesDecryptedWorkbookInInputOrder(t *testing.T) {
	t.Setenv("TOMCAT_ENCRYPTION", "CCCCCCCCCCCCCCCC")
	t.Setenv("HORASPHERE_CONFIG_KEY", "AAAAAAAAAAAAAAAA")
	const key = "@@@@@@@@@@@@@@@@"
	horasphereDir := createTestHorasphereCheckout(t)
	inputPath := filepath.Join(t.TempDir(), "credentials.xlsx")
	outputPath := filepath.Join(t.TempDir(), "decrypted.xlsx")
	createEncryptedWorkbook(t, inputPath, [][]string{
		{"username", "password"},
		{"first-user", encryptTestValue(t, key, "first-password")},
		{"second-user", encryptTestValue(t, key, "second-password")},
	})

	var out bytes.Buffer
	if err := (&App{}).Execute([]string{"decrypt", "--input", inputPath, "--output", outputPath, "--horasphere-dir", horasphereDir}, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), fmt.Sprintf("Decrypted 2 rows: %s\n", outputPath); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	result, err := excelize.OpenFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	rows, err := result.GetRows("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"username", "password"},
		{"first-user", "first-password"},
		{"second-user", "second-password"},
	}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", rows, want)
	}
}

func createTestHorasphereCheckout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "intelcom-shared", "src", "main", "java", "com", "horasphere", "intelcom", "shared", "domain", "endpoint", "EndPointCredential.java")
	if err := os.MkdirAll(filepath.Dir(source), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte(`public static final String CODE_END_POINT_KEY = "BBBBBBBBBBBBBBBB";`), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDeriveEndpointKey(t *testing.T) {
	got, err := deriveEndpointKey("AAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBB", "CCCCCCCCCCCCCCCC")
	if err != nil || got != "@@@@@@@@@@@@@@@@" {
		t.Fatalf("unexpected derived key or error: %q, %v", got, err)
	}
	got, err = deriveEndpointKey("AAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAA")
	if err != nil || got != "AAAAAAAAAAAAAAAA" {
		t.Fatalf("unexpected derived key or error: %q, %v", got, err)
	}
	for _, invalid := range []string{"short", "éééééééé"} {
		if _, err := deriveEndpointKey(invalid, "BBBBBBBBBBBBBBBB", "CCCCCCCCCCCCCCCC"); err == nil {
			t.Fatal("expected invalid key error")
		}
	}
}

func TestDecryptExcelDoesNotWriteOutputOnInvalidValue(t *testing.T) {
	const key = "1234567890123456"
	inputPath := filepath.Join(t.TempDir(), "credentials.xlsx")
	outputPath := filepath.Join(t.TempDir(), "decrypted.xlsx")
	createEncryptedWorkbook(t, inputPath, [][]string{
		{"username", "password"},
		{"valid-user", encryptTestValue(t, key, "valid")},
		{"invalid-user", "not-base64!"},
	})

	_, err := decryptExcelFile(inputPath, outputPath, key)
	if err == nil || !strings.Contains(err.Error(), "row 3") {
		t.Fatalf("got %v, want an error identifying the second workbook row", err)
	}
	if _, err := os.Stat(outputPath); !os.IsNotExist(err) {
		t.Fatalf("output should not be created for invalid input, stat err=%v", err)
	}
}

func createEncryptedWorkbook(t *testing.T, path string, rows [][]string) {
	t.Helper()
	file := excelize.NewFile()
	defer file.Close()
	for rowIndex, row := range rows {
		for colIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(colIndex+1, rowIndex+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := file.SetCellValue("Sheet1", cell, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := file.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func encryptTestValue(t *testing.T, key, value string) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte(value)
	padding := block.BlockSize() - len(plaintext)%block.BlockSize()
	for i := 0; i < padding; i++ {
		plaintext = append(plaintext, byte(padding))
	}
	encrypted := make([]byte, len(plaintext))
	for offset := 0; offset < len(plaintext); offset += block.BlockSize() {
		block.Encrypt(encrypted[offset:offset+block.BlockSize()], plaintext[offset:offset+block.BlockSize()])
	}
	return base64.StdEncoding.EncodeToString(encrypted)
}
