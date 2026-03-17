package main

import (
    "context"
    "encoding/json"
    "log"
    "net/http"
    "os"
    "time"

    "github.com/jmoiron/sqlx"
    _ "github.com/ClickHouse/clickhouse-go/v2"
    "github.com/streadway/amqp"
)

type ViewEvent struct {
    UserID      uint32 `json:"user_id"`
    VideoID     uint32 `json:"video_id"`
    WatchedSecs uint16 `json:"watched_seconds"`
    Timestamp   int64  `json:"timestamp"`
}

func main() {
    ctx := context.Background()

    // ClickHouse
    clickHost := os.Getenv("CLICKHOUSE_HOST")
    clickPort := os.Getenv("CLICKHOUSE_PORT")
    chConn, err := sqlx.Connect("clickhouse", clickHost+":"+clickPort)
    if err != nil {
        log.Fatal(err)
    }

    // RabbitMQ
    rabbitURL := os.Getenv("RABBITMQ_URL")
    conn, err := amqp.Dial(rabbitURL)
    if err != nil {
        log.Fatal(err)
    }
    ch, _ := conn.Channel()
    _, _ = ch.QueueDeclare(
        "user_events",
        true,
        false,
        false,
        false,
        nil,
    )

    // Worker для обработки очереди
    go func() {
        msgs, _ := ch.Consume("user_events", "", true, false, false, false, nil)
        for msg := range msgs {
            var event ViewEvent
            json.Unmarshal(msg.Body, &event)

            // проверяем, есть ли событие
            var count int
            _ = chConn.Get(&count, "SELECT count() FROM video_history WHERE user_id=? AND video_id=?", event.UserID, event.VideoID)

            if count == 0 {
                batch, _ := chConn.PrepareBatch(ctx, "INSERT INTO video_history")
                batch.Append(event.UserID, event.VideoID, event.WatchedSecs, time.Unix(event.Timestamp, 0))
                batch.Send()
            }
        }
    }()

    // HTTP handler
    http.HandleFunc("/batch-views", func(w http.ResponseWriter, r *http.Request) {
        var events []ViewEvent
        if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
            http.Error(w, err.Error(), http.StatusBadRequest)
            return
        }

        for _, e := range events {
            body, _ := json.Marshal(e)
            ch.Publish("", "user_events", false, false, amqp.Publishing{
                ContentType: "application/json",
                Body:        body,
            })
        }

        w.WriteHeader(http.StatusOK)
    })

    log.Println("Microservice running on :8082")
    http.ListenAndServe(":8082", nil)
}