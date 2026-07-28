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
type GeoData struct{
	Status string `json:"status"`
	Country string `json:"country"`
	City string `json:"city"`
	RegionName string `json:"regionName"`
	Isp string `json:"isp"`
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	Device string `json:"device"`
	Ip string `json:"ip"`
}

type BrevoContact struct {
	Email string `json:"email"`
	Name string `json:"name,omitempty"`
}


type BrevoPayload struct {
	Sender BrevoContact `json:"sender"`
	To 	[]BrevoContact `json:"to"`
	Subject string `json:"subject"`
	HTMLContent string `json:"htmlContent"`
}

func sendDataToEmail(data *GeoData){
	html:=fmt.Sprintf(`
		<h2>Nueva visita registrada</h2>
		<ul>
			<li><b>Ip:</b>%s</li>
			<li><b>Dispositivo:</b>%s</li>
			<li><b>Ubicación:</b>%s</li>
			<li><b>ISP:</b>%s</li>
			<li><b>Coordenadas:</b><a href="https://maps.google.com/?q=%f,%f">%f,%f</a> </li>
		</ul>
	`,data.Ip,data.Device,data.City,data.Country,data.RegionName,data.Isp,data.Lat,data.Lon,data.Lat,data.Lon)

	payload:= BrevoPayload{
		Sender:BrevoContact{
			Name: "Rastraedor go",
			Email:"noreply@kesasoft.com",
		},
		To:[]BrevoContact{
			{Email:"jzuritapalomino@gmail.com",Name:"Admin"},
		},
		Subject:fmt.Sprintf("Alerta: Nueva IP capturada (%s)",data.Ip),
		HTMLContent:html,
	}
	jsondata,err:= json.Marshal(payload)
	if err!=nil{
		log.Println("Error al codificar JSON para brevo",err)
		return
	}
	client:=&http.Client{Timeout:10*time.Second}

	req,err:=http.NewRequest("POST","https://api.brevo.com/v3/smtp/email",bytes.NewBuffer(jsondata))
	if err != nil {
		log.Println("Error al crear la petición a Brevo",err)
		return
	}

	apiKey:=os.Getenv("BREVO_API_KEY")
	if apiKey ==""{
		apiKey="ckeysib-api-example"
	}

	req.Header.Set("Content-Type","application/json")
	req.Header.Set("Accept","application/json")
	req.Header.Set("api-key",apiKey)

	resp,err:= client.Do(req)

	if err!= nil{
		log.Println("Error al enviasr petición a Brevo:",err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >=400{
		body,_:= io.ReadAll(resp.Body)
		log.Printf("Error de brevo (status %d): %s", resp.StatusCode,string(body))
	}else{
		log.Println("¡Correro enviado con éxito a través de brevo")
	}
}

func getDevice(userAgent string)string{
	ua:=strings.ToLower(userAgent)
	if strings.Contains(ua,"iphone"){
		return "Celular (iphone)"
	}else if strings.Contains(ua,"android"){
		if strings.Contains(ua,"mobile"){
			return "Celular (Android)"
		}
		return "Tabler (Android)"
	}else if strings.Contains(ua,"ipad"){
		return "Tablet (ipad)"
	}else if strings.Contains(ua,"windows"){
		return "PC (Windows)"
	}else if strings.Contains(ua,"macintosh") || strings.Contains(ua, "mac os"){
		return "PC (Mac)"
	}else if strings.Contains(ua,"linux"){
		return "PC (linux)"
	}
	return "Dispositivo Desconocido"
}

func getLocation(ip string) *GeoData{
	if ip=="127.0.0.1" || ip=="::1"{
		return &GeoData{Country:"Localhost",City:"Tu propia PC",Status:"success"}
	}
	url:=fmt.Sprintf("http://ip-api.com/json/%s",ip)
	resp,err:=http.Get(url)
	if err != nil{
		return nil
	}
	defer resp.Body.Close()

	var data GeoData

	if err:= json.NewDecoder(resp.Body).Decode(&data); err!= nil{
		return nil
	}
	return &data
}

func main(){
	http.HandleFunc("/foto.jpeg",func(w http.ResponseWriter, r*http.Request){
		ip:= r.Header.Get("X-Forwarded-For")
		if ip!= ""{
			ip=strings.Split(ip,",")[0]
			ip=strings.TrimSpace(ip)
		}else{
			var err error
			ip,_,err= net.SplitHostPort(r.RemoteAddr)
			if err != nil{
				ip = r.RemoteAddr
			}
		}



		geo:=getLocation(ip)
		if geo ==nil{
			geo= &GeoData{}
		}

		geo.Ip = ip
		geo.Device= getDevice(r.UserAgent())
		sendDataToEmail(geo)

		pathImage := filepath.Join("storage","foto.jpg")
		http.ServeFile(w,r,pathImage)
	})

	port := os.Getenv("PORT")
	if port ==""{
		port = "8080"
	}
	fmt.Printf("server runing in port :%s",port)
	if err:= http.ListenAndServe(":"+port,nil); err != nil{
		log.Fatal(err)
	}
}