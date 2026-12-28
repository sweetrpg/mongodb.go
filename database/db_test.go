package database

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"github.com/sweetrpg/common.go/logging"
	"github.com/sweetrpg/mongodb.go/constants"
	"go.mongodb.org/mongo-driver/bson"
)

type DbTestSuite struct {
	suite.Suite
}

type DBObject struct {
	Key   string `bson:"key"`
	Value string `bson:"value"`
}

func (suite *DbTestSuite) SetupTest() {
	_ = os.Unsetenv(constants.DB_URI)
	_ = os.Unsetenv(constants.DB_NAME)
	_ = os.Unsetenv(constants.DB_HOST)
	_ = os.Unsetenv(constants.DB_SCHEME)
	_ = os.Unsetenv(constants.DB_USER)
	_ = os.Unsetenv(constants.DB_PW)
	_ = os.Unsetenv(constants.DB_PORT)
	_ = os.Unsetenv(constants.DB_OPTS)
}

func (suite *DbTestSuite) TestBuildURLFromURI() {
	_ = os.Setenv(constants.DB_URI, "mongo://user:pass@host:12345/db?opts=these")
	dbUrl, dbName, err := buildDbURL()
	suite.Require().NoError(err)
	assert.Equal(suite.T(), "mongo", dbUrl.Scheme)
	assert.Equal(suite.T(), "user", dbUrl.User.Username())
	// assert.Equal(t, dbUrl.User.Password(), "pass")
	assert.Equal(suite.T(), "host:12345", dbUrl.Host)
	assert.Equal(suite.T(), "these", dbUrl.Query().Get("opts"))
	assert.Equal(suite.T(), "db", dbName)
}

func (suite *DbTestSuite) TestBuildURLFromParts() {
	_ = os.Setenv(constants.DB_NAME, "db")
	_ = os.Setenv(constants.DB_HOST, "host")
	_ = os.Setenv(constants.DB_SCHEME, "mongo")
	_ = os.Setenv(constants.DB_USER, "user")
	_ = os.Setenv(constants.DB_PW, "pass")
	_ = os.Setenv(constants.DB_PORT, "12345")
	_ = os.Setenv(constants.DB_OPTS, "opts=these")

	dbUrl, dbName, err := buildDbURL()
	suite.Require().NoError(err)
	assert.Equal(suite.T(), "mongo", dbUrl.Scheme)
	assert.Equal(suite.T(), "user", dbUrl.User.Username())
	// assert.Equal(t, dbUrl.User.Password(), "pass")
	assert.Equal(suite.T(), "host:12345", dbUrl.Host)
	assert.Equal(suite.T(), "these", dbUrl.Query().Get("opts"))
	assert.Equal(suite.T(), "db", dbName)
}

func (suite *DbTestSuite) TestInvalidURL() {
	for _, tc := range []struct{ name, uri string }{
		{"empty", ""},
		{"malformed", "mongodb://user:secret@localhost/%zz"},
		{"missing scheme", "//localhost/db"},
		{"missing host", "mongodb:///db"},
		{"missing path", "mongodb://localhost"},
		{"empty database", "mongodb://localhost/"},
		{"multiple segments", "mongodb://localhost/db/extra"},
	} {
		suite.Run(tc.name, func() {
			suite.T().Setenv(constants.DB_URI, tc.uri)
			_, _, err := buildDbURL()
			suite.Require().Error(err)
			suite.NotContains(err.Error(), "secret")
			suite.Error(SetupDatabase())
		})
	}
}

func (suite *DbTestSuite) TestMissingDatabaseConfig() {
	suite.Error(SetupDatabase())
}

func (suite *DbTestSuite) TestInvalidClientOptions() {
	suite.T().Setenv(constants.DB_URI, "mongodb://localhost/db?maxPoolSize=invalid")
	suite.Error(SetupDatabase())
}

func (suite *DbTestSuite) setupDatabase() {
	suite.T().Helper()
	suite.T().Setenv(constants.DB_URI, os.Getenv("TEST_DB_URI"))
	logging.Init()
	suite.Require().NoError(SetupDatabase())
	suite.T().Cleanup(TeardownDatabase)
}

func (suite *DbTestSuite) TestInsert() {
	suite.setupDatabase()

	doc := DBObject{
		Key:   "inserted-key",
		Value: "inserted-value",
	}

	id, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), id)
}

func (suite *DbTestSuite) TestUpdate() {
	suite.setupDatabase()

	doc := DBObject{
		Key:   "update-key",
		Value: "update-value",
	}

	id, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), id)

	object, err := Get[DBObject](os.Getenv("TEST_COLLECTION"), id)
	assert.NotNil(suite.T(), object)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), "update-key", object.Key)
	assert.Equal(suite.T(), "update-value", object.Value)

	newObject := DBObject{
		Key:   object.Key,
		Value: "changed-value",
	}

	matched, modified, err := Update[DBObject](os.Getenv("TEST_COLLECTION"), id, newObject)
	assert.Nil(suite.T(), err)
	assert.EqualValues(suite.T(), 1, matched)
	assert.EqualValues(suite.T(), 1, modified)

	object, err = Get[DBObject](os.Getenv("TEST_COLLECTION"), id)
	assert.NotNil(suite.T(), object)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), "update-key", object.Key)
	assert.Equal(suite.T(), "changed-value", object.Value)
}

func (suite *DbTestSuite) TestDelete() {
	suite.setupDatabase()

	doc := DBObject{
		Key:   "deleted-key",
		Value: "deleted-value",
	}

	id, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), id)

	deleted, err := Delete[DBObject](os.Getenv("TEST_COLLECTION"), id)
	assert.True(suite.T(), deleted)
	assert.NoError(suite.T(), err)
}

func (suite *DbTestSuite) TestGet() {
	suite.setupDatabase()

	doc := DBObject{
		Key:   "gotten-key",
		Value: "gotten-value",
	}

	id, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), id)

	object, err := Get[DBObject](os.Getenv("TEST_COLLECTION"), id)
	assert.NotNil(suite.T(), object)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), "gotten-key", object.Key)
	assert.Equal(suite.T(), "gotten-value", object.Value)
}

func (suite *DbTestSuite) TestQueryAll() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("query-key-%d", i),
			Value: fmt.Sprintf("query-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{{Key: "key", Value: bson.D{{Key: "$regex", Value: "^query-key-"}}}}
	sort := bson.D{{Key: "key", Value: 1}} // Sort by key ascending
	proj := bson.D{{Key: "key", Value: 1}}
	var start int64 = 1
	limit := 2
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), limit, len(models))

	model1 := models[0]
	assert.Equal(suite.T(), "query-key-1", model1.Key)
	assert.Equal(suite.T(), "", model1.Value)

	model2 := models[1]
	assert.Equal(suite.T(), "query-key-2", model2.Key)
	assert.Equal(suite.T(), "", model2.Value)
}

func (suite *DbTestSuite) TestQueryNone() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("query-key-%d", i),
			Value: fmt.Sprintf("query-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{}
	sort := bson.D{}
	proj := bson.D{}
	var start int64 = 1
	limit := 2
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), limit, len(models))

	model1 := models[0]
	assert.NotEmpty(suite.T(), model1.Key)
	assert.NotEmpty(suite.T(), model1.Value)

	model2 := models[1]
	assert.NotEmpty(suite.T(), model2.Key)
	assert.NotEmpty(suite.T(), model2.Value)
}

func (suite *DbTestSuite) TestQueryLimit0() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("query-key-%d", i),
			Value: fmt.Sprintf("query-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{}
	sort := bson.D{}
	proj := bson.D{}
	var start int64 = 1
	limit := 0
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
}

func (suite *DbTestSuite) TestQuerySorted() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("sorted-key-%d", i),
			Value: fmt.Sprintf("sorted-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{{Key: "key", Value: bson.D{{Key: "$regex", Value: "^sorted-key-"}}}}
	sort := bson.D{{Key: "key", Value: 1}} // Sort by key ascending
	proj := bson.D{}
	var start int64 = 1
	limit := 2
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), limit, len(models))

	model1 := models[0]
	assert.Equal(suite.T(), "sorted-key-1", model1.Key)
	assert.Equal(suite.T(), "sorted-value-1", model1.Value)

	model2 := models[1]
	assert.Equal(suite.T(), "sorted-key-2", model2.Key)
	assert.Equal(suite.T(), "sorted-value-2", model2.Value)
}

func (suite *DbTestSuite) TestQueryFiltered() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("query-key-%d", i),
			Value: fmt.Sprintf("query-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{{Key: "key", Value: bson.D{{Key: "$regex", Value: "^query-key-"}}}}
	sort := bson.D{}
	proj := bson.D{}
	var start int64 = 1
	limit := 2
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), limit, len(models))

	model1 := models[0]
	assert.Equal(suite.T(), "query-key-1", model1.Key)
	assert.Equal(suite.T(), "query-value-1", model1.Value)

	model2 := models[1]
	assert.Equal(suite.T(), "query-key-2", model2.Key)
	assert.Equal(suite.T(), "query-value-2", model2.Value)
}

func (suite *DbTestSuite) TestQueryProjected() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("projected-key-%d", i),
			Value: fmt.Sprintf("projected-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{{Key: "key", Value: bson.D{{Key: "$regex", Value: "^projected-key-"}}}}
	sort := bson.D{}
	proj := bson.D{{Key: "key", Value: 1}}
	var start int64 = 1
	limit := 5
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), models)
	assert.Nil(suite.T(), err)
	assert.Equal(suite.T(), limit, len(models))

	for i := 0; i < len(models); i++ {
		assert.True(suite.T(), strings.HasPrefix(models[i].Key, "projected-key-"))
		assert.Equal(suite.T(), "", models[i].Value)
	}
}

func (suite *DbTestSuite) TestQueryInvalidStart() {
	suite.setupDatabase()

	// insert docs
	for i := 0; i < 10; i++ {
		doc := DBObject{
			Key:   fmt.Sprintf("query-key-%d", i),
			Value: fmt.Sprintf("query-value-%d", i),
		}
		_, err := Insert[DBObject](os.Getenv("TEST_COLLECTION"), doc)
		assert.NoError(suite.T(), err)
	}

	filter := bson.D{}
	sort := bson.D{}
	proj := bson.D{}
	var start int64 = -1
	limit := 2
	models, err := Query[DBObject](os.Getenv("TEST_COLLECTION"), filter, sort, proj, start, limit)
	assert.NotNil(suite.T(), err)
	assert.Nil(suite.T(), models)
}

// run the test suite
func TestDbTestSuite(t *testing.T) {
	suite.Run(t, new(DbTestSuite))
}
