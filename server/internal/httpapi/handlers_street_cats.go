package httpapi

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/service"
)

var errInvalidStreetCatID = apperr.Invalid("无效的记录ID")

// listStreetCats GET /api/v1/street-cats
func (a *api) listStreetCats(c *gin.Context) error {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	result, err := a.svc.StreetCats.List(c.Request.Context(), limit, offset)
	if err != nil {
		return err
	}
	c.JSON(200, result)
	return nil
}

// getStreetCat GET /api/v1/street-cats/:id
func (a *api) getStreetCat(c *gin.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return errInvalidStreetCatID
	}
	cat, err := a.svc.StreetCats.Get(c.Request.Context(), id)
	if err != nil {
		return err
	}
	c.JSON(200, cat)
	return nil
}

// createStreetCat POST /api/v1/street-cats
func (a *api) createStreetCat(c *gin.Context) error {
	userID, err := userIDOf(c)
	if err != nil {
		return err
	}
	var input service.StreetCatInput
	if err := c.ShouldBindJSON(&input); err != nil {
		return apperr.Invalid("请求参数不正确")
	}
	cat, err := a.svc.StreetCats.Create(c.Request.Context(), userID, input)
	if err != nil {
		return err
	}
	c.JSON(201, cat)
	return nil
}

// updateStreetCat PUT /api/v1/street-cats/:id
func (a *api) updateStreetCat(c *gin.Context) error {
	userID, err := userIDOf(c)
	if err != nil {
		return err
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return errInvalidStreetCatID
	}
	var input service.StreetCatInput
	if err := c.ShouldBindJSON(&input); err != nil {
		return apperr.Invalid("请求参数不正确")
	}
	cat, err := a.svc.StreetCats.Update(c.Request.Context(), id, userID, input)
	if err != nil {
		return err
	}
	c.JSON(200, cat)
	return nil
}

// deleteStreetCat DELETE /api/v1/street-cats/:id
func (a *api) deleteStreetCat(c *gin.Context) error {
	userID, err := userIDOf(c)
	if err != nil {
		return err
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return errInvalidStreetCatID
	}
	if err := a.svc.StreetCats.Delete(c.Request.Context(), id, userID); err != nil {
		return err
	}
	c.JSON(204, nil)
	return nil
}
