package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

type UserRepo struct {
	coll *mongo.Collection
}

func NewUserRepo(coll *mongo.Collection) *UserRepo {
	return &UserRepo{coll: coll}
}

// EnsureIndexes creates required indexes for users collection
func (r *UserRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "org_id", Value: 1}, {Key: "username", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create user indexes: %w", err)
	}
	return nil
}

// FindByID retrieves a user by ID
func (r *UserRepo) FindByID(ctx context.Context, id primitive.ObjectID) (*models.User, error) {
	var user models.User
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user %s: %w", id.Hex(), err)
	}
	return &user, nil
}

// FindByUsername retrieves a user by org and username
func (r *UserRepo) FindByUsername(ctx context.Context, orgID primitive.ObjectID, username string) (*models.User, error) {
	var user models.User
	err := r.coll.FindOne(ctx, bson.M{"org_id": orgID, "username": username}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil // Not found, but not an error
	}
	if err != nil {
		return nil, fmt.Errorf("find user by username %s: %w", username, err)
	}
	return &user, nil
}

// Authenticate verifies credentials and returns the user if valid
func (r *UserRepo) Authenticate(ctx context.Context, orgID primitive.ObjectID, username, password string) (*models.User, error) {
	user, err := r.FindByUsername(ctx, orgID, username)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	// Update last login time
	now := time.Now()
	r.coll.UpdateOne(ctx, bson.M{"_id": user.ID}, bson.M{"$set": bson.M{"last_login_at": now}})
	user.LastLoginAt = &now

	return user, nil
}

// CreateDefaultAdmin creates the default admin user if it doesn't exist
func (r *UserRepo) CreateDefaultAdmin(ctx context.Context, orgID primitive.ObjectID) (*models.User, error) {
	existing, err := r.FindByUsername(ctx, orgID, models.DefaultAdminUsername)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil // Already exists
	}

	// Hash the default password
	hash, err := bcrypt.GenerateFromPassword([]byte(models.DefaultAdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		ID:           primitive.NewObjectID(),
		OrgID:        orgID,
		Username:     models.DefaultAdminUsername,
		PasswordHash: string(hash),
		CreatedAt:    time.Now(),
	}

	_, err = r.coll.InsertOne(ctx, user)
	if mongo.IsDuplicateKeyError(err) {
		// Race condition
		return r.FindByUsername(ctx, orgID, models.DefaultAdminUsername)
	}
	if err != nil {
		return nil, fmt.Errorf("create default admin: %w", err)
	}
	return user, nil
}

// Insert creates a new user
func (r *UserRepo) Insert(ctx context.Context, user *models.User) error {
	user.ID = primitive.NewObjectID()
	user.CreatedAt = time.Now()

	_, err := r.coll.InsertOne(ctx, user)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}
