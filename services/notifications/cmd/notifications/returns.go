package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopclass/commerce/contracts"
)

// Return emails: the request is confirmed, the operator's decision is sent
// (with their note), and the customer hears when the goods arrive back. The
// refund email itself follows from PaymentRefunded. Guests get their
// documents link, from which they can follow the request.

var returnReasonLabels = map[string]string{
	"DAMAGED":          "Artikulli është dëmtuar",
	"WRONG_ITEM":       "Mora artikullin e gabuar",
	"NOT_AS_DESCRIBED": "Artikulli nuk përputhet me përshkrimin",
	"CHANGED_MIND":     "Ndryshova mendje",
	"OTHER":            "Arsye tjetër",
}

// returnEmail is the subject and message (without greeting) for a return
// event, or ok=false for an event that sends nothing.
func returnEmail(eventType string, data contracts.ReturnStatusData, contact orderContact, now time.Time) (subject, text string, ok bool) {
	order := shortOrder(data.OrderID)
	link := orderDocumentsURL(data.OrderID, contact.CustomerID, now)
	note := ""
	if data.DecisionNote != "" {
		note = "\n\nShënim nga ekipi: " + strings.TrimSpace(data.DecisionNote)
	}
	switch {
	case eventType == contracts.ReturnRequested:
		reason := returnReasonLabels[data.Reason]
		if reason == "" {
			reason = data.Reason
		}
		return fmt.Sprintf("Kërkesa për kthim e porosisë %s u mor | Pantreg", order),
			fmt.Sprintf("Morëm kërkesën tënde për kthimin e porosisë %s. Arsyeja: %s.", order, reason) +
				"\n\nEkipi ynë do ta shqyrtojë dhe do të të njoftojmë me email. Ky hap nuk nis automatikisht rimbursimin." +
				"\n\nStatusi i kërkesës: " + link, true
	case eventType == contracts.ReturnDecided && data.Status == "APPROVED":
		return fmt.Sprintf("Kthimi i porosisë %s u miratua | Pantreg", order),
			fmt.Sprintf("Kërkesa jote për kthimin e porosisë %s u miratua.", order) + note +
				"\n\n" + strings.TrimSpace("Rimbursimi kryhet pasi produkti të mbërrijë te ne dhe të kontrollohet. "+supportLine()) +
				"\n\nStatusi i kërkesës: " + link, true
	case eventType == contracts.ReturnDecided && data.Status == "REJECTED":
		return fmt.Sprintf("Kërkesa për kthim e porosisë %s u refuzua | Pantreg", order),
			fmt.Sprintf("Kërkesa jote për kthimin e porosisë %s nuk u miratua.", order) + note +
				supportParagraph() + "\n\nDetajet: " + link, true
	case eventType == contracts.ReturnReceived:
		return fmt.Sprintf("Produkti i kthyer nga porosia %s u pranua | Pantreg", order),
			fmt.Sprintf("Produkti që ktheve nga porosia %s mbërriti te ne.", order) +
				" Rimbursimi po përgatitet; do të të njoftojmë me email kur të kryhet." +
				"\n\nDetajet: " + link, true
	default:
		return "", "", false
	}
}

// supportParagraph is the support sentence as its own paragraph, or "".
func supportParagraph() string {
	if line := supportLine(); line != "" {
		return "\n\n" + line
	}
	return ""
}
