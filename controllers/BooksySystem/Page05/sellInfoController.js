const moment = require('moment/moment');
const db = require('../../../config/db');

/**
 * 出荷明細を検索
 */
exports.sellInfo = (req, res) => {

    console.log('******     sellInfo   start    ******');

    const sellSql = `
      select * from sell_info
      `;


    const bookSql = `
    select * from book_info
    `;

    db.query(sellSql, (err, sellResult) => {
        if (err) {
            console.log('sellERR', err);
            return res.send({ code: 1, message: err.message });
        }

        console.log('******     sell sucess end    ******');

        db.query(bookSql, (err, bookResult) => {

            if (err) {
                console.log('sellERR', err);
                return res.send({ code: 1, message: err.message });
            }

            sellResult.map((item) => {
                const price = bookResult.find(res => item.bk_sql_no === res.sql_no).price
                item.key = item.sql_no
                item.price = price
                item.book_name = bookResult.find(res => item.bk_sql_no === res.sql_no).book_name
                item.total = item.amount * price
                item.sell_date = moment(item.sell_date).format('YYYY/MM/DD');
            })

            // console.log('sellResult', sellResult)//
            // console.log('bookResult', bookResult)
            res.send({

                code: 0,
                data: {
                    sellInfo: sellResult,
                },
            });
        })
    });
}