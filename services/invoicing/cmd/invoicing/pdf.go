package main

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// document is an issued invoice or credit note.
type document struct {
	ID, OrderID, CustomerID, Type, Number, Currency string
	Recipient, BuyerName, BuyerAddress              string
	RelatedInvoiceID, RelatedNumber, FiscalStatus   string
	Issuer                                          issuer
	TotalMinor, VATMinor                            int64
	IssuedAt                                        time.Time
	Lines                                           []draftLine
}

// renderDocumentPDF creates a self-contained, paginated PDF with the standard
// Helvetica font. Albanian letters are transliterated (e/c); a certified
// fiscal template with embedded fonts replaces this once fiscalization is
// connected.
func renderDocumentPDF(doc document) []byte {
	title := "FATURE / INVOICE"
	if doc.Type == "CREDIT_NOTE" {
		title = "NOTE KREDITI / CREDIT NOTE"
	}
	header := []string{
		strings.ToUpper(doc.Issuer.Name), title, "",
		"Shitesi / Seller: " + doc.Issuer.LegalName,
		"NUI / Tax no: " + orDash(doc.Issuer.TaxNumber) + "   Adresa: " + orDash(doc.Issuer.Address),
		"Bleresi / Buyer: " + orDash(doc.BuyerName) + "   " + doc.BuyerAddress,
		"Numri / Number: " + doc.Number + "   Data: " + doc.IssuedAt.UTC().Format("2006-01-02"),
		"Porosia / Order: " + doc.OrderID,
	}
	if doc.RelatedNumber != "" {
		header = append(header, "Korrigjon faturen / Corrects invoice: "+doc.RelatedNumber)
	}
	header = append(header, "", "#  PERSHKRIMI / ITEM               SASIA   TVSH%      TVSH        SHUMA",
		"-------------------------------------------------------------------------------")
	pages := [][]string{}
	page := append([]string(nil), header...)
	vatByRate := map[int64]int64{}
	for index, line := range doc.Lines {
		if len(page) >= 34 {
			pages = append(pages, page)
			page = []string{title + " " + doc.Number + " (vazhdim / continued)", ""}
		}
		description := line.Description
		if len(description) > 30 {
			description = description[:30]
		}
		page = append(page, fmt.Sprintf("%-2d %-30s %5d %6s %10s %12s", index+1, description, line.Quantity,
			formatRate(line.VATRateBps), formatMinor(line.VATMinor, doc.Currency), formatMinor(line.NetMinor, doc.Currency)))
		if line.DiscountMinor > 0 {
			page = append(page, fmt.Sprintf("   zbritje / discount %s", formatMinor(line.DiscountMinor, doc.Currency)))
		}
		vatByRate[line.VATRateBps] += line.VATMinor
	}
	page = append(page, "")
	for _, rate := range []int64{1800, 800, 0} {
		if amount, ok := vatByRate[rate]; ok {
			page = append(page, fmt.Sprintf("TVSH / VAT %s: %s", formatRate(rate), formatMinor(amount, doc.Currency)))
		}
	}
	page = append(page,
		"TOTALI (me TVSH) / TOTAL (VAT incl.): "+formatMinor(doc.TotalMinor, doc.Currency),
		"",
		"Statusi fiskal / Fiscal status: "+doc.FiscalStatus,
	)
	if doc.FiscalStatus == "NOT_FISCALIZED" {
		page = append(page, "Ky dokument nuk eshte fiskalizuar. / This document is not fiscalized.")
	}
	pages = append(pages, page)

	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"}
	kids := make([]string, 0, len(pages))
	for i, contentLines := range pages {
		pageObject := 4 + i*2
		contentObject := pageObject + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", pageObject))
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", contentObject),
			streamPDF(contentLines),
		)
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, object := range objects {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func formatRate(bps int64) string {
	return fmt.Sprintf("%d%%", bps/100)
}

func streamPDF(lines []string) string {
	var content strings.Builder
	content.WriteString("BT\n/F1 13 Tf\n40 800 Td\n")
	for i, line := range lines {
		if i > 0 {
			content.WriteString("0 -20 Td\n")
		}
		if i == 1 {
			content.WriteString("/F1 16 Tf\n")
		} else if i == 2 {
			content.WriteString("/F1 9 Tf\n")
		}
		content.WriteString("(" + pdfText(line) + ") Tj\n")
	}
	content.WriteString("ET")
	return "<< /Length " + strconv.Itoa(content.Len()) + " >>\nstream\n" + content.String() + "\nendstream"
}

var transliteration = strings.NewReplacer("ë", "e", "Ë", "E", "ç", "c", "Ç", "C")

func pdfText(value string) string {
	value = transliteration.Replace(value)
	var clean strings.Builder
	for _, r := range value {
		if r < 32 || r > 126 {
			clean.WriteByte('?')
			continue
		}
		if r == '\\' || r == '(' || r == ')' {
			clean.WriteByte('\\')
		}
		clean.WriteRune(r)
	}
	return clean.String()
}

func formatMinor(amount int64, currency string) string {
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}
	return fmt.Sprintf("%s%s %d.%02d", sign, currency, amount/100, amount%100)
}
