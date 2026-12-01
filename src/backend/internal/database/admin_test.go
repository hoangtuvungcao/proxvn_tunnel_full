package database

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"proxvn/backend/internal/models"
)

func TestAdministratorSafetyAndMissingUsers(t *testing.T) {
	d := testDatabase(t)
	admin := testUser(t, d, "administrator")
	if err := d.SetUserRole(admin.ID.String(), models.UserRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteUser(admin.ID.String()); !errors.Is(err, ErrLastAdministrator) {
		t.Fatalf("deleting last administrator: %v", err)
	}
	if err := d.SetUserRole(admin.ID.String(), models.UserRoleUser); !errors.Is(err, ErrLastAdministrator) {
		t.Fatalf("demoting last administrator: %v", err)
	}
	if err := d.SetUserRole(admin.ID.String(), models.UserRoleAdmin); err != nil {
		t.Fatalf("retaining administrator role: %v", err)
	}
	if err := d.SetUserRole(admin.ID.String(), "owner"); !errors.Is(err, ErrInvalidUserRole) {
		t.Fatalf("unsupported role: %v", err)
	}
	missing := uuid.New().String()
	if err := d.SetUserRole(missing, models.UserRoleAdmin); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("changing missing account role: %v", err)
	}
	if err := d.DeleteUser(missing); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("deleting missing account: %v", err)
	}
	second := testUser(t, d, "second-admin")
	if err := d.SetUserRole(second.ID.String(), models.UserRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteUser(admin.ID.String()); err != nil {
		t.Fatalf("deleting administrator when another exists: %v", err)
	}
	if err := d.SetUserRole(second.ID.String(), models.UserRoleUser); !errors.Is(err, ErrLastAdministrator) {
		t.Fatalf("remaining administrator was unprotected: %v", err)
	}
}

func TestConcurrentAdministratorChangesRetainOneAdministrator(t *testing.T) {
	d := testDatabase(t)
	admins := []*models.User{testUser(t, d, "first-admin"), testUser(t, d, "second-admin")}
	for _, admin := range admins {
		if err := d.SetUserRole(admin.ID.String(), models.UserRoleAdmin); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 24 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			var err error
			id := admins[i%len(admins)].ID.String()
			if i%3 == 0 {
				err = d.DeleteUser(id)
			} else {
				err = d.SetUserRole(id, models.UserRoleUser)
			}
			if err != nil && !errors.Is(err, ErrLastAdministrator) && !errors.Is(err, ErrUserNotFound) {
				t.Errorf("concurrent administrator update: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	var count int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("administrator count after concurrent removal = %d; want 1", count)
	}
}
