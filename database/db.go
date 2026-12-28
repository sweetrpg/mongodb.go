package database

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/sweetrpg/common.go/logging"
	"github.com/sweetrpg/mongodb.go/constants"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var Db *mongo.Database
var client *mongo.Client

func buildDbURL() (*url.URL, string, error) {
	dbUri, found := os.LookupEnv(constants.DB_URI)
	if found {
		dbUrl, err := url.Parse(dbUri)
		if err != nil {
			// The parse error includes the original URI, which may contain credentials.
			return nil, "", fmt.Errorf("invalid DB_URI")
		}
		if dbUrl.Scheme == "" || dbUrl.Hostname() == "" {
			return nil, "", fmt.Errorf("DB_URI must include a scheme and host")
		}
		dbName := strings.TrimPrefix(dbUrl.Path, "/")
		if dbName == "" || strings.Contains(dbName, "/") {
			return nil, "", fmt.Errorf("DB_URI must include a single database name")
		}

		return dbUrl, dbName, nil
	}

	dbScheme := os.Getenv(constants.DB_SCHEME)
	dbUser := os.Getenv(constants.DB_USER)
	dbPW := os.Getenv(constants.DB_PW)
	dbHost := os.Getenv(constants.DB_HOST)
	dbPort, portFound := os.LookupEnv(constants.DB_PORT)
	dbOpts := os.Getenv(constants.DB_OPTS)
	dbName := os.Getenv(constants.DB_NAME)
	if dbScheme == "" || dbHost == "" || dbName == "" {
		return nil, "", fmt.Errorf("set DB_URI or provide DB_SCHEME, DB_HOST and DB_NAME")
	}

	var host string
	if portFound {
		host = fmt.Sprintf("%s:%s", dbHost, dbPort)
	} else {
		host = dbHost
	}

	dbUrl := &url.URL{
		Scheme:     dbScheme,
		Host:       host,
		User:       url.UserPassword(dbUser, dbPW),
		Path:       dbName,
		RawQuery:   dbOpts,
		ForceQuery: true,
	}

	return dbUrl, dbName, nil
}

// SetupDatabase initializes the database instance. It returns an error if the
// configuration is invalid or the MongoDB client cannot be initialized.
func SetupDatabase() error {
	dbUrl, dbName, err := buildDbURL()
	if err != nil {
		return err
	}
	conn, err := mongo.Connect(context.TODO(), options.Client().ApplyURI(dbUrl.String()))
	if err != nil {
		return fmt.Errorf("initialize MongoDB client: %w", err)
	}

	logging.Logger.Info("Setting up database", "dbName", dbName)
	client = conn
	Db = client.Database(dbName)
	return nil
}

// TeardownDatabase closes the connection to the database.
// It should be called when the application is shutting down.
func TeardownDatabase() {
	if client != nil {
		if err := client.Disconnect(context.TODO()); err != nil {
			logging.Logger.Error("Error while disconnecting from database", "error", err.Error())
		}
	}
}

// Get a single document from the database.
func Get[T any](collection string, id primitive.ObjectID) (*T, error) {
	logging.Logger.Debug(fmt.Sprintf("Using '%s' collection on DB", collection))
	coll := Db.Collection(collection)

	filter := bson.D{{Key: "_id", Value: id}}
	var model T
	err := coll.FindOne(context.TODO(), filter).Decode(&model)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}

		logging.Logger.Error(fmt.Sprintf("Failed to decode document: %+v", err))
		return nil, err
	}

	return &model, nil
}

// Query the database for multiple documents.
//
// @Param collectionName The name of the collection to query.
//
// @Param filter A BSON document specifying a filter to apply to the query.
//
// @Param sort A BSON document specifying how to sort the returned results.
//
//	{'field': order}
//	where 'field' is the name of the field in the database, and <order> is an integer value specifying
//	whether the field should be sorted ascending (1) or descending (-1)
//
// @Param projection A BSON document specifying a specific set of fields to return or ignore
//
//	{'field': value}
//	where 'field' is the name of the field in the database, and <value> is an integer value specifying
//	whether the field should be returned (1, excluding others) or ignored (0)
//
// @Param start The starting document for the query results.
//
// @Param limit The maximum number of documents to return in the query.
//
// @Return An array of the documents matching the query parameters, or an error.
func Query[T any](collectionName string, filter bson.D, sort bson.D, projection bson.D, start int64, limit int) ([]*T, error) {
	logging.Logger.Debug(fmt.Sprintf("Using '%s' collection on DB", collectionName),
		"filter", filter,
		"sort", sort,
		"projection", projection,
		"start", start,
		"limit", limit)
	collection := Db.Collection(collectionName)

	if start < 0 {
		return nil, fmt.Errorf("start must be greater than or equal to 0")
	}
	if limit < 0 {
		return nil, fmt.Errorf("limit must be greater than or equal to 0")
	}

	logging.Logger.Info(fmt.Sprintf("Querying for '%s'...", collectionName))

	if filter == nil {
		filter = bson.D{}
	}

	opts := options.Find().
		SetSkip(start).
		SetLimit(int64(limit))
	logging.Logger.Debug("find options", "opts", opts)

	if len(sort) > 0 {
		logging.Logger.Info("Setting sort", "sort", sort)
		opts.SetSort(sort)
	}

	if len(projection) > 0 {
		logging.Logger.Info("Setting projection", "projection", projection)
		opts.SetProjection(projection)
	}

	cursor, err := collection.Find(context.TODO(), filter, opts)
	logging.Logger.Debug("find results", "cursor", cursor, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying to find documents", "collectionName", collectionName, "error", err)
		return nil, err
	}

	var results []*T
	err = cursor.All(context.TODO(), &results)
	logging.Logger.Debug("cursor.All", "results", results, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying to fetch documents", "collectionName", collectionName, "error", err)
		return nil, err
	}

	logging.Logger.Debug("query results", "results", results)
	var models []*T
	for _, r := range results {
		logging.Logger.Debug("iterating over results", "r", r)
		var model *T
		bsonBytes, err := bson.Marshal(r)
		if err != nil {
			logging.Logger.Error("Failed to marshal BSON", "err", err)
		}
		logging.Logger.Debug("bson.Marshal", "bsonBytes", bsonBytes)

		if err := bson.Unmarshal(bsonBytes, &model); err != nil {
			logging.Logger.Error("Failed to unmarshal BSON to struct", "err", err)
		}

		logging.Logger.Debug("appending model", "model", model)
		models = append(models, model)
	}

	logging.Logger.Debug("returning", "models", models)
	return models, nil
}

// Insert a new document into the database.
func Insert[T any](collectionName string, doc T) (primitive.ObjectID, error) {
	logging.Logger.Info("Inserting new document into collection...", "collectionName", collectionName)
	collection := Db.Collection(collectionName)

	result, err := collection.InsertOne(context.TODO(), doc)
	logging.Logger.Debug("insert result", "result", result, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying to insert documents into collection", "collectionName", collectionName, "error", err)
		return primitive.NilObjectID, err
	}

	id, ok := result.InsertedID.(primitive.ObjectID)
	logging.Logger.Info("Document inserted", "id", id, "ok", ok)
	return id, nil
}

// Update a document in the database.
func Update[T any](collectionName string, id primitive.ObjectID, doc T) (int, int, error) {
	logging.Logger.Info("Updating document in collection...", "collectionName", collectionName, "id", id)
	collection := Db.Collection(collectionName)

	filter := bson.D{{Key: "_id", Value: id}}
	logging.Logger.Debug("update filter", "filter", filter)

	data, err := bson.Marshal(doc)
	if err != nil {
		logging.Logger.Error("Error while trying prepare document for update in collection", "collectionName", collectionName, "id", id, "error", err)
		return 0, 0, err
	}
	logging.Logger.Debug("marshal document", "data", data)
	var update bson.D
	err = bson.Unmarshal(data, &update)
	logging.Logger.Debug("unmarshaled", "update", update, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying prepare document for update in collection", "collectionName", collectionName, "id", id, "data", data, "error", err)
		return 0, 0, err
	}
	logging.Logger.Debug("unmarshal document", "updates", update)

	result, err := collection.UpdateOne(context.TODO(), filter, bson.D{{Key: "$set", Value: update}})
	logging.Logger.Debug("update result", "result", result, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying to update document in collection", "collectionName", collectionName, "id", id, "error", err)
		return 0, 0, err
	}

	logging.Logger.Info("Document updated", "id", id, "matched", result.MatchedCount, "modified", result.ModifiedCount)
	return int(result.MatchedCount), int(result.ModifiedCount), nil
}

// Delete a document from the database.
func Delete[T any](collectionName string, id primitive.ObjectID) (bool, error) {
	logging.Logger.Info("Using collection on DB", "collectionName", collectionName, "id", id)
	collection := Db.Collection(collectionName)

	filter := bson.D{{Key: "_id", Value: id}}

	result, err := collection.DeleteOne(context.TODO(), filter)
	logging.Logger.Debug("delete result", "result", result, "err", err)
	if err != nil {
		logging.Logger.Error("Error while trying to delete documents from collection", "collectionName", collectionName, "id", id, "error", err)
		return false, err
	}

	logging.Logger.Info("Deleted document", "count", result.DeletedCount)
	return (result.DeletedCount > 0), nil
}
