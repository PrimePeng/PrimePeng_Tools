package pkg

import (
	"fmt"

	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB is the global database handle.
var DB *gorm.DB

// InitDB opens the database connection and runs auto-migration.
func InitDB() error {
	var dialector gorm.Dialector

	if config.C.DBDriver == "mysql" {
		dsn := fmt.Sprintf(
			"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			config.C.DBUser, config.C.DBPass, config.C.DBHost, config.C.DBPort, config.C.DBName,
		)
		dialector = mysql.Open(dsn)
	} else {
		dialector = sqlite.Open(config.C.DBPath)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return err
	}

	DB = db
	return db.AutoMigrate(
		&model.Admin{},
		&model.Category{},
		&model.Tool{},
		&model.Api{},
		&model.User{},
		&model.PluginSetting{},
		&model.Setting{},
		&model.MiniProgram{},
		&model.UserOpenid{},
	)
}
