const db = require('../config/db');
const jwt = require('jsonwebtoken');
const { jwtSecretKey } = require('../config/jwtSecretKey');
/**
 * 加密
 */
const bcrypt = require('bcryptjs');
const valiFunction = require('../utils/valiFunction');

/**
 * 新規処理
 */
exports.registerController = (req, res) => {

  console.log('*****  register  start   *****');

  //判空
  let { userName, password, mail } = req.body.userInfo;

  if (valiFunction.isEmpty(userName) || valiFunction.isEmpty(password)) {

    console.log('*****  register  input null   *****');

    return res.send({ code: 1, message: 'Name、Password、mailを入力してください' });
  }

  const userSelectSql = `select * from user where user_name= ? ;`;

  console.log(userSelectSql);

  //判重
  db.query(userSelectSql, userName, (err, result) => {
    if (err) {

      console.log('*****  register  db fail   *****');

      return res.send({ code: 1, message: err.message });
    }
    console.log(result);

    if (result.length > 0) {

      console.log('*****  register  nukk   *****');

      return res.send({ code: 1, message: 'ユーザーが存在しています' });
    }

    const passwordB = bcrypt.hashSync(password, 10);

    //写真
    const imgList = [
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/10.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/11.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/12.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/13.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/14.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/15.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/16.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/17.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/18.jpeg',
      'https://xd-video-pc-img.oss-cn-beijing.aliyuncs.com/xdclass_pro/default/head_img/19.jpeg',
    ];

    const num = Math.floor(Math.random() * 10 + 1);

    const userInsertSql = 'insert into user (user_name,password,mail,head_img) value (?,?,?,?)';

    db.query(userInsertSql, [userName, passwordB, mail, imgList[num]], (err, result) => {

      if (err) {

        console.log('*****  register  db err   *****');

        return res.send({ code: 1, message: err.message });
      }

      console.log('*****  register  end   *****');

      res.send({ code: 0, message: '会員作成成功！', data: { action: 'register' } });
    });
  });
};
/**
 * ログイン処理
 */
exports.loginController = (req, res) => {

  console.log('*****  login  start   *****');

  let { userName, password } = req.body.userInfo;

  const userSelectSql = `select * from user where user_name = ?`;
  db.query(userSelectSql, userName, (err, result) => {
    if (err) {
      console.log('*****  login  db err   *****');
      console.log(err);
      return res.send({ code: 1, message: err.message });
    }
    console.log(result);
    if (result.length == 0) {
      console.log('*****  login  data null   *****');
      return res.send({ code: 1, message: '会員が存在しないみたい、新規会員登録しょう！' });
    }

    //密碼加密
    const compareState = bcrypt.compareSync(password, result[0].password);

    if (!compareState) {
      console.log('*****  login  fail   *****');
      return res.send({ code: 1, message: 'アカウントまたはパスワード間違えました!' });
    }
    const user = { ...result[0], password: '' };
    const token = jwt.sign(user, jwtSecretKey, { expiresIn: '24h' });
    const sql_no = user.sql_no;
    console.log('*****  login  end   *****');
    res.send({ code: 0, message: 'ログイン成功', token: 'Bearer ' + token, sql_no: sql_no, data: { action: 'login' } });
  });
};

/**
 * ユーザー資料
 */
exports.userInfoController = (req, res) => {

  console.log('*****  userInfo  start   *****');

  const token = req.headers.authorization;

  const userInfo = jwt.verify(token.split('Bearer ')[1], jwtSecretKey);

  console.log(userInfo);

  console.log('*****  userInfo  end   *****');

  res.send({ code: 0, data: { action: 'userInfo', userName: userInfo.user_name, mail: userInfo.mail, headImg: userInfo.head_img } });

};

/**
 * item検索処理
 */
exports.itemInfoController = (req, res) => {

  console.log('*****  itemInfo  start   *****');

  const kind = req.body.kind;

  const sql = `
  select *
  from bookdata.item
  where kind = '${kind}'
  `;

  db.query(sql, (err, result) => {
    if (err) {
      console.log('*****  itemInfo  db err   *****');
      console.log('itemInfoERR', err);
      return res.send({ code: 1, message: err.message });
    }

    console.log('*****  itemInfo  end   *****');

    res.send({ code: 0, data: { action: 'itemInfo', itemInfo: result } });

  });
};
