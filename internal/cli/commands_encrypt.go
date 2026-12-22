package cli

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

func cmdEncrypt(_ *App, args []string, out io.Writer) error {
	return runEncrypt(args, out, endpointKey)
}

func runEncrypt(args []string, out io.Writer, getKey func(string) (string, error)) error {
	fs := flag.NewFlagSet("encrypt", flag.ContinueOnError)
	input := fs.String("input", "", "Excel workbook or CSV with username and cleartextpassword columns (default: ~/Downloads/cleartoencripted.xlsx)")
	output := fs.String("output", "", "output workbook path (default: ~/Downloads/<name>_encrypte.xlsx)")
	horasphereDir := fs.String("horasphere-dir", "../horasphere-intelcom-web", "path to the Horasphere source checkout")
	if done, err := parseFlags(fs, args, out); done {
		return err
	}
	if *input == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("resolve Downloads folder: %w", err)
		}
		*input = filepath.Join(home, "Downloads", "cleartoencripted.xlsx")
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
		*output = filepath.Join(home, "Downloads", base+"_encrypte.xlsx")
	}
	key, err := getKey(*horasphereDir)
	if err != nil {
		return err
	}
	count, err := encryptExcelFile(*input, *output, key)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Encrypted %d rows: %s\n", count, *output)
	return err
}

func encryptExcelFile(inputPath, outputPath, key string) (int, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return 0, fmt.Errorf("invalid AES key: %w", err)
	}
	workbook, err := openEncryptionWorkbook(inputPath)
	if err != nil {
		return 0, fmt.Errorf("open input workbook: %w", err)
	}

	defer workbook.Close()
	sheets := workbook.GetSheetList()
	if len(sheets) == 0 {
		return 0, fmt.Errorf("input workbook has no worksheets")
	}
	sheet := sheets[0]
	rows, err := workbook.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return 0, fmt.Errorf("read worksheet %q: %w", sheet, err)
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("worksheet %q is empty", sheet)
	}
	usernameCol, passwordCol, lastCol := -1, -1, 0
	for i, header := range rows[0] {
		switch strings.ToLower(strings.TrimSpace(header)) {
		case "username":
			if usernameCol >= 0 {
				return 0, fmt.Errorf("duplicate username column")
			}
			usernameCol = i
		case "cleartextpassword":
			if passwordCol >= 0 {
				return 0, fmt.Errorf("duplicate cleartextpassword column")
			}
			passwordCol = i
		case "encryptedpassword":
			return 0, fmt.Errorf("worksheet already has an encryptedpassword column")
		}
	}
	if usernameCol < 0 || passwordCol < 0 {
		return 0, fmt.Errorf("worksheet %q must have username and cleartextpassword columns in its first row", sheet)
	}
	for _, row := range rows {
		if len(row) > lastCol {
			lastCol = len(row)
		}
	}
	dimension, err := workbook.GetSheetDimension(sheet)
	if err != nil {
		return 0, fmt.Errorf("read worksheet dimensions: %w", err)
	}
	parts := strings.Split(dimension, ":")
	dimensionCol, _, err := excelize.CellNameToCoordinates(parts[len(parts)-1])
	if err != nil {
		return 0, fmt.Errorf("invalid worksheet dimensions: %w", err)
	}
	if dimensionCol > lastCol {
		lastCol = dimensionCol
	}
	column := lastCol + 1
	headerCell, err := excelize.CoordinatesToCellName(column, 1)
	if err != nil {
		return 0, fmt.Errorf("cannot add encryptedpassword column: %w", err)
	}
	if err := workbook.SetCellStr(sheet, headerCell, "encryptedpassword"); err != nil {
		return 0, err
	}

	count := 0
	for i, row := range rows[1:] {
		username := cellAt(row, usernameCol)
		password := ""
		if passwordCol < len(row) {
			password = row[passwordCol]
		}
		if username == "" && password == "" {
			continue
		}
		if username == "" || password == "" {
			return 0, fmt.Errorf("worksheet row %d must contain both username and cleartextpassword", i+2)
		}
		inputCell, err := excelize.CoordinatesToCellName(passwordCol+1, i+2)
		if err != nil {
			return 0, err
		}
		formula, err := workbook.GetCellFormula(sheet, inputCell)
		if err != nil {
			return 0, fmt.Errorf("read worksheet row %d: %w", i+2, err)
		}
		cellType, err := workbook.GetCellType(sheet, inputCell)
		if err != nil {
			return 0, fmt.Errorf("read worksheet row %d: %w", i+2, err)
		}
		if formula != "" || (cellType != excelize.CellTypeSharedString && cellType != excelize.CellTypeInlineString) {
			return 0, fmt.Errorf("worksheet row %d: cleartextpassword must be a text cell, not a formula or number", i+2)
		}
		encoded := encryptWithBlock(block, password)
		if len(encoded) > 32767 {
			return 0, fmt.Errorf("worksheet row %d: encrypted password exceeds the Excel cell limit", i+2)
		}
		outputCell, err := excelize.CoordinatesToCellName(column, i+2)
		if err != nil {
			return 0, err
		}
		if err := workbook.SetCellStr(sheet, outputCell, encoded); err != nil {
			return 0, err
		}
		count++
	}
	if count == 0 {
		return 0, fmt.Errorf("worksheet %q contains no username/password rows", sheet)
	}
	if err := saveNewWorkbook(workbook, outputPath); err != nil {
		return 0, err
	}
	return count, nil
}

func encryptWithBlock(block cipher.Block, plaintext string) string {
	padded := []byte(plaintext)
	padding := block.BlockSize() - len(padded)%block.BlockSize()
	for i := 0; i < padding; i++ {
		padded = append(padded, byte(padding))
	}
	encrypted := make([]byte, len(padded))
	for offset := 0; offset < len(padded); offset += block.BlockSize() {
		block.Encrypt(encrypted[offset:offset+block.BlockSize()], padded[offset:offset+block.BlockSize()])
	}
	return base64.StdEncoding.EncodeToString(encrypted)
}

func openEncryptionWorkbook(path string) (*excelize.File, error) {
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return excelize.OpenFile(path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	workbook := excelize.NewFile()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	for row := 1; ; row++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			workbook.Close()
			return nil, fmt.Errorf("read CSV record %d: %w", row, err)
		}
		for col, value := range record {
			if row == 1 && col == 0 {
				value = strings.TrimPrefix(value, "\ufeff")
			}
			if len([]rune(value)) > 32767 {
				workbook.Close()
				return nil, fmt.Errorf("CSV record %d, column %d exceeds the Excel cell limit", row, col+1)
			}
			cell, err := excelize.CoordinatesToCellName(col+1, row)
			if err != nil {
				workbook.Close()
				return nil, fmt.Errorf("CSV record %d, column %d: %w", row, col+1, err)
			}
			if err := workbook.SetCellStr("Sheet1", cell, value); err != nil {
				workbook.Close()
				return nil, fmt.Errorf("CSV record %d, column %d: %w", row, col+1, err)
			}
		}
	}
	return workbook, nil
}
