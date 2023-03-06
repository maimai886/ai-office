const express = require('express');
const router = express.Router();
const userController = require('../controllers/userController');
const expressJoi = require('@escook/express-joi');
const Check = require('../utils/valiFunction');
/**
 *　新規処理
 */
router.post('/register', expressJoi(Check.userCheck), userController.registerController);
/**
 * ログイン処理
 */
router.post('/login', expressJoi(Check.loginCheck), userController.loginController);
/**
 * ユーザー資料
 */
router.post('/userInfo', userController.userInfoController);
/**
 * item訊息
 */
router.post('/itemInfo', userController.itemInfoController);

module.exports = router;
