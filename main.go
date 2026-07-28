package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GeoData ampliada con campos avanzados de red (Org, AS, Proxy, Mobile, Hosting)
type GeoData struct {
	Status     string  `json:"status"`
	Country    string  `json:"country"`
	City       string  `json:"city"`
	RegionName string  `json:"regionName"`
	Isp        string  `json:"isp"`
	Org        string  `json:"org"`
	AS         string  `json:"as"`
	Mobile     bool    `json:"mobile"`
	Proxy      bool    `json:"proxy"`
	Hosting    bool    `json:"hosting"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Device     string  `json:"device"`
	Ip         string  `json:"ip"`
}

type BrevoContact struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type BrevoPayload struct {
	Sender      BrevoContact   `json:"sender"`
	To          []BrevoContact `json:"to"`
	Subject     string         `json:"subject"`
	HTMLContent string         `json:"htmlContent"`
}

// Imprime estructuras de datos en formato JSON legible en la consola de Render
func logPrettyJSON(tag string, v interface{}) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Printf("[%s] Error formateando JSON: %v", tag, err)
		return
	}
	fmt.Printf("\n=== [%s] ===\n%s\n===================\n", tag, string(data))
}

func sendDataToEmail(data *GeoData) {
	// Imprimir los datos capturados en formato JSON estructurado
	logPrettyJSON("DATOS CAPTURADOS DE LA VISITA", data)

	// Dar formato visual a las alertas de seguridad
	proxyText := "No"
	if data.Proxy {
		proxyText = "<span style='color: red; font-weight: bold;'>SÍ (VPN/Proxy/Tor detectado)</span>"
	}

	mobileText := "No (Línea Fija / Wi-Fi)"
	if data.Mobile {
		mobileText = "SÍ (Conexión Datos Móviles 4G/5G)"
	}

	html := fmt.Sprintf(`
		<h2>Nueva visita registrada</h2>
		<ul>
			<li><b>IP:</b> %s</li>
			<li><b>Dispositivo:</b> %s</li>
			<li><b>Ubicación:</b> %s, %s (%s)</li>
			<li><b>ISP (Proveedor):</b> %s</li>
			<li><b>Organización / Red:</b> %s (%s)</li>
			<li><b>¿Red Móvil?:</b> %s</li>
			<li><b>¿Usa VPN / Proxy?:</b> %s</li>
			<li><b>Coordenadas aproximadas:</b> <a href="https://maps.google.com/?q=%f,%f">%f, %f</a></li>
		</ul>
	`,
		data.Ip,
		data.Device,
		data.City, data.Country, data.RegionName,
		data.Isp,
		data.Org, data.AS,
		mobileText,
		proxyText,
		data.Lat, data.Lon, data.Lat, data.Lon,
	)

	payload := BrevoPayload{
		Sender: BrevoContact{
			Name:  "Rastreador Go",
			Email: "noreply@kesasoft.com",
		},
		To: []BrevoContact{
			{Email: "jzuritapalomino@gmail.com", Name: "Admin"},
		},
		Subject:     fmt.Sprintf("Alerta: Nueva IP capturada (%s)", data.Ip),
		HTMLContent: html,
	}

	jsondata, err := json.Marshal(payload)
	if err != nil {
		log.Println("[ERROR] Error al codificar JSON para Brevo:", err)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("POST", "https://api.brevo.com/v3/smtp/email", bytes.NewBuffer(jsondata))
	if err != nil {
		log.Println("[ERROR] Error al crear la petición a Brevo:", err)
		return
	}

	apiKey := os.Getenv("BREVO_API_KEY")
	if apiKey == "" {
		log.Println("[ADVERTENCIA] BREVO_API_KEY no encontrada en variables de entorno. Usando clave por defecto.")
		apiKey = "ckeysib-api-example"
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		log.Println("[ERROR] Error al enviar petición a Brevo:", err)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// Intenta parsear la respuesta para imprimirla formateada
	var respJSON interface{}
	if err := json.Unmarshal(body, &respJSON); err == nil {
		logPrettyJSON(fmt.Sprintf("RESPUESTA BREVO (HTTP %d)", resp.StatusCode), respJSON)
	} else {
		log.Printf("[RESPUESTA BREVO HTTP %d]: %s\n", resp.StatusCode, string(body))
	}

	if resp.StatusCode >= 400 {
		log.Printf("[ERROR BREVO] Revisa el código de estado %d y el JSON anterior.", resp.StatusCode)
	} else {
		log.Println("[ÉXITO] Correo enviado a través de Brevo.")
	}
}

func getDevice(userAgent string) string {
	ua := strings.ToLower(userAgent)
	if strings.Contains(ua, "iphone") {
		return "Celular (iPhone)"
	} else if strings.Contains(ua, "android") {
		if strings.Contains(ua, "mobile") {
			return "Celular (Android)"
		}
		return "Tablet (Android)"
	} else if strings.Contains(ua, "ipad") {
		return "Tablet (iPad)"
	} else if strings.Contains(ua, "windows") {
		return "PC (Windows)"
	} else if strings.Contains(ua, "macintosh") || strings.Contains(ua, "mac os") {
		return "PC (Mac)"
	} else if strings.Contains(ua, "linux") {
		return "PC (Linux)"
	}
	return "Dispositivo Desconocido"
}

func getLocation(ip string) *GeoData {
	if ip == "127.0.0.1" || ip == "::1" {
		return &GeoData{
			Country: "Localhost",
			City:    "Tu propia PC",
			Status:  "success",
			Isp:     "Red Local",
		}
	}

	// Solicitamos datos adicionales especificando los campos requeridos en ip-api.com
	url := fmt.Sprintf("http://ip-api.com/json/%s?fields=status,country,city,regionName,isp,org,as,mobile,proxy,hosting,lat,lon", ip)
	resp, err := http.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var data GeoData
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil
	}
	return &data
}

func main() {
	http.HandleFunc("/foto.jpeg", func(w http.ResponseWriter, r *http.Request) {
		ip := r.Header.Get("X-Forwarded-For")
		if ip != "" {
			ip = strings.Split(ip, ",")[0]
			ip = strings.TrimSpace(ip)
		} else {
			var err error
			ip, _, err = net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
		}

		geo := getLocation(ip)
		if geo == nil {
			geo = &GeoData{}
		}

		geo.Ip = ip
		geo.Device = getDevice(r.UserAgent())

		// Ejecutamos el envío de correo y el registro en consola
		sendDataToEmail(geo)

		pathImage := filepath.Join("storage", "foto.jpg")
		http.ServeFile(w, r, pathImage)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Printf("Servidor ejecutándose en el puerto: %s\n", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal(err)
	}
}