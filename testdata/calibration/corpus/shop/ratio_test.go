package shop_test

// Deliberate interaction-ratio violations for the calibration corpus: every
// test verifies how the service talked to its collaborators (spy state) far
// more than what it returned.

import (
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/shop"
	"example.com/calibcorpus/shoptest"
)

func wiring() (*shoptest.SpyRepo, *shoptest.SpyMailer, *shoptest.SpyAuditor, *shop.Service) {
	repo := &shoptest.SpyRepo{Orders: map[string]shop.Order{}}
	mailer := &shoptest.SpyMailer{}
	auditor := &shoptest.SpyAuditor{}
	return repo, mailer, auditor, shop.New(repo, mailer, auditor)
}

func TestPlaceNotifiesBuyer(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-1", Items: []string{"book"}}, "ada@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "ada@example.com|order o-1")
	check.Eq(t, auditor.Events[0], "placed:o-1")
}

func TestPlaceAuditsEvent(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-2", Items: []string{"pen"}}, "bob@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "bob@example.com|order o-2")
	check.Eq(t, auditor.Events[0], "placed:o-2")
}

func TestPlaceSavesOnce(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-3", Items: []string{"mug"}}, "cai@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "cai@example.com|order o-3")
	check.Eq(t, auditor.Events[0], "placed:o-3")
}

func TestPlaceRecordsRecipient(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-4", Items: []string{"cap"}}, "dee@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "dee@example.com|order o-4")
	check.Eq(t, auditor.Events[0], "placed:o-4")
}

func TestPlaceRecordsSubject(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-5", Items: []string{"toy"}}, "eli@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "eli@example.com|order o-5")
	check.Eq(t, auditor.Events[0], "placed:o-5")
}

func TestPlaceKeepsSaveOrder(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-6", Items: []string{"pad"}}, "fay@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "fay@example.com|order o-6")
	check.Eq(t, auditor.Events[0], "placed:o-6")
}

func TestPlaceAuditsAfterSave(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-7", Items: []string{"fan"}}, "gus@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "gus@example.com|order o-7")
	check.Eq(t, auditor.Events[0], "placed:o-7")
}

func TestPlaceNotifiesOncePerOrder(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-8", Items: []string{"jar"}}, "hal@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "hal@example.com|order o-8")
	check.Eq(t, auditor.Events[0], "placed:o-8")
}

func TestPlaceRecordsOrderID(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-9", Items: []string{"rug"}}, "ivy@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "ivy@example.com|order o-9")
	check.Eq(t, auditor.Events[0], "placed:o-9")
}

func TestPlaceAuditsPlacedPrefix(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-10", Items: []string{"pot"}}, "joy@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "joy@example.com|order o-10")
	check.Eq(t, auditor.Events[0], "placed:o-10")
}

func TestPlaceSavesGivenItems(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-11", Items: []string{"lid"}}, "kim@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "kim@example.com|order o-11")
	check.Eq(t, auditor.Events[0], "placed:o-11")
}

func TestPlaceRecordsSingleAudit(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-12", Items: []string{"bin"}}, "leo@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "leo@example.com|order o-12")
	check.Eq(t, auditor.Events[0], "placed:o-12")
}

func TestPlaceTouchesAllCollaborators(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-13", Items: []string{"nut"}}, "mia@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(repo.Saved), 1)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "mia@example.com|order o-13")
	check.Eq(t, auditor.Events[0], "placed:o-13")
}

func TestCancelNotifiesBuyer(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-1"] = shop.Order{ID: "c-1", Items: []string{"kept"}}

	err := svc.Cancel("c-1", "ned@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "ned@example.com|cancelled c-1")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-1")
}

func TestCancelAuditsEvent(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-2"] = shop.Order{ID: "c-2", Items: []string{"kept"}}

	err := svc.Cancel("c-2", "oli@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "oli@example.com|cancelled c-2")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-2")
}

func TestCancelRecordsRecipient(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-3"] = shop.Order{ID: "c-3", Items: []string{"kept"}}

	err := svc.Cancel("c-3", "pam@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "pam@example.com|cancelled c-3")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-3")
}

func TestCancelRecordsSubject(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-4"] = shop.Order{ID: "c-4", Items: []string{"kept"}}

	err := svc.Cancel("c-4", "quin@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "quin@example.com|cancelled c-4")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-4")
}

func TestCancelAuditsCancelledPrefix(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-5"] = shop.Order{ID: "c-5", Items: []string{"kept"}}

	err := svc.Cancel("c-5", "rex@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "rex@example.com|cancelled c-5")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-5")
}

func TestCancelNotifiesOnce(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-6"] = shop.Order{ID: "c-6", Items: []string{"kept"}}

	err := svc.Cancel("c-6", "sue@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "sue@example.com|cancelled c-6")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-6")
}

func TestCancelDoesNotSave(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-7"] = shop.Order{ID: "c-7", Items: []string{"kept"}}

	err := svc.Cancel("c-7", "tim@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "tim@example.com|cancelled c-7")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-7")
}

func TestCancelAuditsOnce(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-8"] = shop.Order{ID: "c-8", Items: []string{"kept"}}

	err := svc.Cancel("c-8", "uma@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "uma@example.com|cancelled c-8")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-8")
}

func TestCancelTouchesMailerAndAuditor(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-9"] = shop.Order{ID: "c-9", Items: []string{"kept"}}

	err := svc.Cancel("c-9", "vic@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "vic@example.com|cancelled c-9")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-9")
}

func TestCancelKeepsOtherOrders(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-10"] = shop.Order{ID: "c-10", Items: []string{"kept"}}

	err := svc.Cancel("c-10", "wes@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "wes@example.com|cancelled c-10")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-10")
}

func TestCancelRecordsID(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-11"] = shop.Order{ID: "c-11", Items: []string{"kept"}}

	err := svc.Cancel("c-11", "xan@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "xan@example.com|cancelled c-11")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-11")
}

func TestCancelLeavesRepoUntouched(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-12"] = shop.Order{ID: "c-12", Items: []string{"kept"}}

	err := svc.Cancel("c-12", "yan@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "yan@example.com|cancelled c-12")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-12")
}

func TestCancelAuditTrail(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-13"] = shop.Order{ID: "c-13", Items: []string{"kept"}}

	err := svc.Cancel("c-13", "zoe@example.com")

	check.NoErr(t, err)
	check.Eq(t, len(mailer.Sent), 1)
	check.Eq(t, mailer.Sent[0], "zoe@example.com|cancelled c-13")
	check.Eq(t, len(auditor.Events), 1)
	check.Eq(t, auditor.Events[0], "cancelled:c-13")
}

func TestPlaceSpansCollaboratorChain(t *testing.T) {
	repo, mailer, auditor, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-14", Items: []string{"kit", "box"}}, "abe@example.com")

	check.NoErr(t, err)
	check.Eq(t, repo.Saved[0].ID, "o-14")
	check.Eq(t, mailer.Sent[0], "abe@example.com|order o-14")
	check.Eq(t, len(auditor.Events), 1)
}

func TestCancelChainsNotificationAndAudit(t *testing.T) {
	repo, mailer, auditor, svc := wiring()
	repo.Orders["c-14"] = shop.Order{ID: "c-14", Items: []string{"kept"}}

	err := svc.Cancel("c-14", "bea@example.com")

	check.NoErr(t, err)
	check.Eq(t, mailer.Sent[0], "bea@example.com|cancelled c-14")
	check.Eq(t, auditor.Events[0], "cancelled:c-14")
	check.Eq(t, len(repo.Saved), 0)
}
