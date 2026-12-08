package postgres

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/MahmudovMZ/faizapp/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	CreateUser(ctx context.Context, user *models.User) error
	GetUserByTgID(ctx context.Context, tgId int64) (*models.User, error)
	UpdateUserStatus(ctx context.Context, tgID int64, status string, role *string) error
	AssignSRCode(ctx context.Context, userID string, srCodeID int) error
	GetAssignmentsByUser(ctx context.Context, userID string) ([]*models.SRAssignment, error)
	GetUserByID(ctx context.Context, userID string) (*models.User, error)
	GetWorkGroups(ctx context.Context) ([]models.WorkGroup, error)
	GetTerritoriesByGroup(ctx context.Context, workGroupID int) ([]models.Territory, error)
	GetAvailableSRCodes(ctx context.Context, territoryID int) ([]models.SRCode, error)
	AssignSRCodeAndUpdate(ctx context.Context, tgID int64, status string, role *string, userID string, srCodeID int) error
	AssignSVTerritoryAndUpdate(ctx context.Context, tgID int64, status string, role *string, superVisorID string, territoryID int) error
	AssignSVWorkGroupAndUpdate(ctx context.Context, tgID int64, status string, role *string, supervisorID string, workGroupID int) error
	CreatePhoto(ctx context.Context, photo *models.Photo) error
	CountPhotosByUser(ctx context.Context, userID string) (int, error)
	CreatePendingUser(ctx context.Context, tgID int64, fullName string) (*models.User, error)
	UpdateUserContact(ctx context.Context, tgID int64, fullName string, phone string) error
	PhotoExistsForMessage(ctx context.Context, tgID int64, tgMsgID int) (bool, error)
	MarkRegistrationLinkSent(ctx context.Context, tgID int64) (bool, error)
	PhotoReportByPeriod(ctx context.Context, startDate time.Time, endDate time.Time) ([]models.ReportRow, error)
	MonthlyReportByPeriod(ctx context.Context, startDate time.Time, endDate time.Time) ([]models.ReportRow, error)
	GetApprovedTgIDByRole(ctx context.Context, role string) ([]int64, error)
	IsReportSent(ctx context.Context, day string, kind string) (bool, error)
	MarkReportSent(ctx context.Context, day string, kind string) error
	IsPhotoQueueEmpty(ctx context.Context) (bool, error)
	GetDispatcherCandidates(ctx context.Context) ([]models.User, error)
}

type FaizAppRepo struct {
	Pool *pgxpool.Pool
}

func NewFaizAppRepo(pool *pgxpool.Pool) *FaizAppRepo {
	return &FaizAppRepo{
		Pool: pool,
	}
}

func (r *FaizAppRepo) CreateUser(ctx context.Context, user *models.User) error {
	log.Println("[REPOSITORY] creating user")
	query := `INSERT INTO users (tg_id, full_name, phone) values ($1, $2, $3)`

	_, err := r.Pool.Exec(ctx, query, user.TgID, user.FullName, user.Phone)
	if err != nil {
		return err
	}
	return nil
}

func (r *FaizAppRepo) GetUserByTgID(ctx context.Context, tgId int64) (*models.User, error) {
	log.Println("[REPOSITORY] getting user by tgId")
	var user models.User
	query := `SELECT id,tg_id,full_name,phone,role,status,created_at FROM users WHERE tg_id = $1`
	err := r.Pool.QueryRow(ctx, query, tgId).Scan(
		&user.ID,
		&user.TgID,
		&user.FullName,
		&user.Phone,
		&user.Role,
		&user.Status,
		&user.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}
func (r *FaizAppRepo) UpdateUserStatus(ctx context.Context, tgID int64, status string, role *string) error {
	log.Println("[REPOSITORY] updating user")
	query := `
      UPDATE users
SET status = $1,
    role = $2
WHERE tg_id = $3
  AND status = 'pending'
    `
	result, err := r.Pool.Exec(
		ctx,
		query,
		status,
		role,
		tgID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found or already processed")
	}

	return nil
}

func (r *FaizAppRepo) AssignSRCodeAndUpdate(
	ctx context.Context,
	tgID int64,
	status string,
	role *string,
	userID string,
	srCodeID int,
) error {
	log.Println("[REPOSITORY] assigning SR code and updating user")

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	insertQuery := `
		INSERT INTO sr_assignments (user_id, sr_code_id)
		VALUES ($1, $2)
	`

	if _, err := tx.Exec(ctx, insertQuery, userID, srCodeID); err != nil {
		return err
	}

	updateQuery := `
		UPDATE users
		SET status = $1,
		    role = $2
		WHERE id = $3
		  AND tg_id = $4
		  AND status = 'pending'
	`

	result, err := tx.Exec(
		ctx,
		updateQuery,
		status,
		role,
		userID,
		tgID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("user not found or already processed")
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return nil
}
func (r *FaizAppRepo) GetAssignmentsByUser(ctx context.Context, userID string) ([]*models.SRAssignment, error) {
	log.Println("[REPOSITORY] getting assignments")
	var assignments []*models.SRAssignment

	query := `SELECT id, sr_code_id, assigned_at FROM sr_assignments WHERE user_id = $1 ORDER BY assigned_at`
	rows, err := r.Pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		assignment := &models.SRAssignment{
			UserID: userID,
		}

		if err := rows.Scan(
			&assignment.ID,
			&assignment.SRCodeID,
			&assignment.AssignedAt); err != nil {
			return nil, err
		}

		assignments = append(assignments, assignment)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return assignments, nil
}
func (r *FaizAppRepo) GetUserByID(ctx context.Context, userID string) (*models.User, error) {
	log.Println("[REPOSITORY] getting user by id")
	var user models.User
	query := `SELECT id, tg_id,full_name,phone,role,status,created_at FROM users WHERE id = $1`
	err := r.Pool.QueryRow(ctx, query, userID).Scan(
		&user.ID,
		&user.TgID,
		&user.FullName,
		&user.Phone,
		&user.Role,
		&user.Status,
		&user.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *FaizAppRepo) AssignSRCode(
	ctx context.Context,
	userID string,
	srCodeID int,
) error {
	log.Println("[REPOSITORY] assigning SR code")

	query := `
		INSERT INTO sr_assignments (user_id, sr_code_id)
		VALUES ($1, $2)
	`

	_, err := r.Pool.Exec(ctx, query, userID, srCodeID)
	return err
}

func (r *FaizAppRepo) AssignSVTerritoryAndUpdate(ctx context.Context,
	tgID int64,
	status string,
	role *string,
	userID string,
	territoryID int) error {
	log.Println("[REPOSITORY] assigning territory supervisor and updating the status")
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	updateTerritoryQuery := `
UPDATE territories
SET supervisor_id = $1
WHERE id = $2
  AND supervisor_id IS NULL
	`

	result1, err := tx.Exec(
		ctx,
		updateTerritoryQuery,
		userID,
		territoryID,
	)
	if err != nil {
		return err
	}

	if result1.RowsAffected() != 1 {
		return fmt.Errorf("territory not found or already assigned")
	}

	updateQuery := `
		UPDATE users
		SET status = $1,
		    role = $2
		WHERE id = $3
		  AND tg_id = $4
		  AND status = 'pending'
	`

	result2, err := tx.Exec(
		ctx,
		updateQuery,
		status,
		role,
		userID,
		tgID,
	)
	if err != nil {
		return err
	}

	if result2.RowsAffected() != 1 {
		return fmt.Errorf("user not found or already processed")
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return nil
}

func (r *FaizAppRepo) AssignSVWorkGroupAndUpdate(
	ctx context.Context,
	tgID int64,
	status string,
	role *string,
	supervisorID string,
	workGroupID int,
) error {
	log.Println("[REPOSITORY] assigning work group supervisor")

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	updateGroupQuery := `
		UPDATE work_groups
		SET supervisor_id = $1
		WHERE id = $2
		  AND supervisor_id IS NULL
	`

	result, err := tx.Exec(
		ctx,
		updateGroupQuery,
		supervisorID,
		workGroupID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("work group not found or already assigned")
	}

	updateUserQuery := `
		UPDATE users
		SET status = $1,
		    role = $2
		WHERE id = $3
		  AND tg_id = $4
		  AND status = 'pending'
	`

	result, err = tx.Exec(
		ctx,
		updateUserQuery,
		status,
		role,
		supervisorID,
		tgID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("user not found or already processed")
	}

	return tx.Commit(ctx)
}

func (r *FaizAppRepo) CreatePendingUser(ctx context.Context, tgID int64, fullName string) (*models.User, error) {
	log.Println("[REPOSITORY] creating pending user")

	query := `INSERT INTO users (tg_id, full_name) VALUES ($1, $2)
			  ON CONFLICT (tg_id) DO UPDATE SET tg_id = EXCLUDED.tg_id
			  RETURNING id, tg_id, full_name, phone, role, status, created_at;`

	var user models.User

	row := r.Pool.QueryRow(ctx, query, tgID, fullName)
	err := row.Scan(&user.ID, &user.TgID, &user.FullName, &user.Phone, &user.Role, &user.Status, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create pending user: %w", err)
	}
	return &user, nil
}

func (r *FaizAppRepo) UpdateUserContact(ctx context.Context, tgID int64, fullName string, phone string) error {
	log.Println("[REPOSITORY] updating user contact")

	query := `UPDATE users SET full_name = $2, phone = $3 WHERE tg_id = $1 AND status = 'pending';`

	tag, err := r.Pool.Exec(ctx, query, tgID, fullName, phone)
	if err != nil {
		return fmt.Errorf("update user contact: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *FaizAppRepo) MarkRegistrationLinkSent(ctx context.Context, tgID int64) (bool, error) {
	log.Println("[REPOSITORY] checking for sent link")
	query := `UPDATE users SET registration_link_sent_at = NOW() WHERE tg_id = $1 AND status = 'pending' AND (phone IS NULL OR phone = '') AND registration_link_sent_at IS NULL;`

	tag, err := r.Pool.Exec(ctx, query, tgID)
	if err != nil {
		return false, fmt.Errorf("mark registration link sent: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}

func (r *FaizAppRepo) GetApprovedTgIDByRole(ctx context.Context, role string) ([]int64, error) {
	log.Println("[REPOSITORY] querying users by role")
	var tgIDs []int64
	query := `SELECT tg_id FROM users WHERE role = $1 AND status = 'approved';`

	rows, err := r.Pool.Query(ctx, query, role)
	if err != nil {
		return nil, fmt.Errorf("get approved tg ID by role: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var tgID int64
		if err := rows.Scan(&tgID); err != nil {
			return nil, fmt.Errorf("get approved tg ID by role: %w", err)
		}
		tgIDs = append(tgIDs, tgID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tgIDs, nil
}
func (r *FaizAppRepo) IsReportSent(ctx context.Context, day string, kind string) (bool, error) {
	log.Println("[REPOSITORY] checking for sent report")
	query := `SELECT EXISTS (SELECT 1 FROM sent_reports WHERE report_date = $1::date AND kind = $2)`

	var exists bool

	err := r.Pool.QueryRow(ctx, query, day, kind).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check sent report: %w", err)
	}
	return exists, nil
}

func (r *FaizAppRepo) MarkReportSent(ctx context.Context, day string, kind string) error {
	log.Println("[REPOSITORY] marking report sent")

	query := `INSERT INTO sent_reports (report_date, kind) VALUES ($1::date, $2) ON CONFLICT DO NOTHING;`

	_, err := r.Pool.Exec(ctx, query, day, kind)
	if err != nil {
		return fmt.Errorf("mark report sent: %w", err)
	}

	return nil
}
func (r *FaizAppRepo) IsPhotoQueueEmpty(ctx context.Context) (bool, error) {
	log.Println("[REPOSITORY] checking the queue length")
	var queue int
	query := `SELECT COUNT(*) FROM photo_jobs WHERE status IN ('pending', 'processing');`

	err := r.Pool.QueryRow(ctx, query).Scan(&queue)
	if err != nil {
		return false, fmt.Errorf("check queue length: %w", err)
	}

	return queue == 0, nil
}

func (r *FaizAppRepo) GetDispatcherCandidates(ctx context.Context) ([]models.User, error) {
	log.Println("[REPOSITORY] getting dispatcher candidates")
	var users []models.User

	query := `SELECT full_name, role, status FROM users WHERE role ILIKE '%Диспетчер%'`

	rows, err := r.Pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("get users by dispatcher: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.FullName, &user.Role, &user.Status); err != nil {
			return nil, fmt.Errorf("get users by dispatcher: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}
