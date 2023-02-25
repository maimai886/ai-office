const express = require('express');
const router = express.Router();
const bookInfoController = require('../../../controllers/BooksySystem/Page02/bookInfoController')

/**
 * 本を検索処理router
 */
router.post('/bookInfo', bookInfoController.bookInfo);

module.exports = router;