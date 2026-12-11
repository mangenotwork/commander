package routers

import (
	"net"
	"net/http"
	"strings"

	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"
	"github.com/mangenotwork/commander/master/handler"
	"github.com/mangenotwork/commander/master/raftcluster"

	"github.com/gin-gonic/gin"
)

var Router *gin.Engine

func init() {
	Router = gin.Default()
}

func Routers() *gin.Engine {
	Router.StaticFS("/static", http.Dir("./static"))

	//模板
	// 自定义模板方法
	//Router.SetFuncMap(template.FuncMap{
	//	//"formatAsDate": FormatAsDate,
	//})

	Router.Delims("{[", "]}")

	//Router.LoadHTMLGlob("views/*")
	Router.LoadHTMLGlob("views/**/*")

	V1()

	return Router
}

// HttpMiddleware http中间件
func HttpMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 等后续中间件（AuthPG）和业务处理完成后再记录，才能拿到当前操作员；
		// 使用 defer 保证即使 handler panic 也能记录请求。
		defer func() {
			ip := GetIP(ctx.Request)
			path := ctx.Request.URL.Path
			account := handler.CurrentOperator(ctx)
			logger.Info("[HTTP]", ip, " | ", path)
			go func(ip, path, account string) {
				_ = new(dao.DaoOperate).SetWithAccount(ip, account, path)
			}(ip, path, account)
		}()
		ctx.Next()
	}
}

// GetIP 获取ip
// - X-Real-IP：只包含客户端机器的一个IP，如果为空，某些代理服务器（如Nginx）会填充此header。
// - X-Forwarded-For：一系列的IP地址列表，以,分隔，每个经过的代理服务器都会添加一个IP。
// - RemoteAddr：包含客户端的真实IP地址。 这是Web服务器从其接收连接并将响应发送到的实际物理IP地址。 但是，如果客户端通过代理连接，它将提供代理的IP地址。
//
// RemoteAddr是最可靠的，但是如果客户端位于代理之后或使用负载平衡器或反向代理服务器时，它将永远不会提供正确的IP地址，因此顺序是先是X-REAL-IP，
// 然后是X-FORWARDED-FOR，然后是 RemoteAddr。 请注意，恶意用户可以创建伪造的X-REAL-IP和X-FORWARDED-FOR标头。
func GetIP(r *http.Request) (ip string) {
	for _, ip := range strings.Split(r.Header.Get("X-Forward-For"), ",") {
		if net.ParseIP(ip) != nil {
			return ip
		}
	}
	if ip = r.Header.Get("X-Real-IP"); net.ParseIP(ip) != nil {
		return ip
	}
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if net.ParseIP(ip) != nil {
			return ip
		}
	}
	return "0.0.0.0"
}

// CorsHandler 跨域中间件
func CorsHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		ctx.Header("Access-Control-Allow-Methods", "*")
		ctx.Header("Access-Control-Allow-Headers", "*")
		ctx.Header("Access-Control-Expose-Headers", "Content-Length, Access-Control-Allow-Origin, "+
			"Access-Control-Allow-Headers,Cache-Control,Content-Language,Content-Type,Expires,Last-Modified,"+
			"Pragma,FooBar") // 跨域关键设置 让浏览器可以解析
		ctx.Header("Access-Control-Max-Age", "172800")          // 缓存请求信息 单位为秒
		ctx.Header("Access-Control-Allow-Credentials", "false") //  跨域请求是否需要带cookie信息 默认设置为true
		ctx.Header("content-type", "application/json")          // 设置返回格式是json
		//Release all option pre-requests
		if ctx.Request.Method == http.MethodOptions {
			ctx.JSON(http.StatusOK, "Options Request!")
		}
		ctx.Next()
	}
}

// LeaderRedirect 集群模式下，非 Leader 节点把请求 307 重定向到 Leader。
// 单机模式或未启用 raft 时直接放行。
// 例外：登录/注册等入口页也重定向，避免用户从 Follower 登录后 token 不通用；
// /raft/status 集群状态接口本地可读，不重定向。
func LeaderRedirect() gin.HandlerFunc {
	return func(c *gin.Context) {
		cluster := raftcluster.Global()
		if cluster == nil || cluster.IsLeader() {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		if path == "/raft/status" {
			c.Next()
			return
		}
		leaderHTTP := cluster.LeaderHTTPAddr()
		if leaderHTTP == "" {
			// 选举中，暂无 Leader：返回 503 让调用方重试
			c.JSON(503, gin.H{"code": 503, "msg": "集群正在选举 Leader，请稍后重试"})
			c.Abort()
			return
		}
		target := "http://" + leaderHTTP + c.Request.URL.RequestURI()
		c.Redirect(307, target)
		c.Abort()
	}
}

// AuthPG 认证  权限验证中间件
// 密码过期后，除修改密码页和退出登录外，其它页面统一跳转到 /password
func AuthPG() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie("authenticate")
		if token != "" {
			j := utils.NewJWT()
			err := j.ParseToken(token)
			if err == nil {
				account := j.GetString("account")
				password := j.GetString("password")
				user, uErr := new(dao.DaoUser).Get()
				if uErr == nil && user != nil && account == user.Account && password == user.Password {
					// 保存当前操作员，供审计中间件写入操作记录
					handler.SetOperator(c, user.Account)
					path := c.Request.URL.Path
					if path != "/password" && path != "/clear" && handler.PasswordExpired(user) {
						c.Redirect(http.StatusFound, "/password")
						return
					}
					c.Next()
					return
				}
			}
		}
		c.Redirect(http.StatusFound, "/")
		return
	}
}

// TODO 请求记录
